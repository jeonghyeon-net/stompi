package effect

import (
	"slices"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// space is what makes a reverb its own: it turns l and r, up to slab frames,
// into their reverb alone. The knobs come smoothed.
type space interface {
	play(l, r, p []float32, c *Context)
}

// registerSpace adds a reverb. Every one of them has the knobs mix, low and
// high, and most have pre, which are taken care of here.
func registerSpace(name, title, about string, make func() space, params ...Param) {
	register(&Kind{Name: name, Title: title, Group: "reverb", About: about, Params: params,
		New: func() Block { return wide(newReverb(make(), params)) }})
}

func secondsKnob(name, title string, least, most, normal float32) Param {
	return Param{Name: name, Title: title, Unit: "s", Min: least, Max: most, Default: normal, Log: true}
}

func preKnob(normal float32) Param {
	return Param{Name: "pre-delay", Title: "Pre-delay", Unit: "ms", Max: 250, Default: normal}
}

func lowKnob(normal float32) Param {
	return Param{Name: "low", Title: "Low cut", Unit: "Hz", Min: 30, Max: 4000, Default: normal, Log: true}
}

func highKnob(normal float32) Param {
	return Param{Name: "high", Title: "High cut", Unit: "Hz", Min: 600, Max: 16000, Default: normal, Log: true}
}

func mixKnob(normal float32) Param { return percentKnob("mix", "Mix", 0, normal) }

type reverb struct {
	space
	params              []Param
	pre, low, high, mix int // where their knobs are; pre may be -1
	knobs               []float32
	started             bool

	line     [2]*signal.Ring
	at       float32 // frames of the pre-delay
	cuts     [2][2]signal.Section
	cut      [2]float32 // Hz
	wet, dry signal.Smooth
	left     [slab]float32
	right    [slab]float32
	quiet    int
	last     float32
}

func newReverb(s space, params []Param) *reverb {
	index := func(name string) int {
		return slices.IndexFunc(params, func(p Param) bool { return p.Name == name })
	}
	r := &reverb{space: s, params: params, knobs: make([]float32, len(params)),
		pre: index("pre-delay"), low: index("low"), high: index("high"), mix: index("mix")}
	if r.pre >= 0 {
		for i := range r.line {
			r.line[i] = signal.NewRing(Rate / 4)
		}
	}
	return r
}

func (r *reverb) ProcessStereo(l, right, p []float32, c *Context) {
	for len(l) > 0 {
		n := min(len(l), slab)
		r.next(l[:n], right[:n], p, c)
		l, right = l[n:], right[n:]
	}
}

func (r *reverb) next(l, right, p []float32, c *Context) {
	n := len(l)
	// asleep once nothing has come in or out for longer than any space keeps
	// a sound to itself
	loud := r.last
	for i, v := range l {
		loud = max(loud, v, -v, right[i], -right[i])
	}
	r.last = 0
	if r.quiet += n; loud >= dust {
		r.quiet = 0
	} else if r.quiet > 5*Rate {
		r.quiet = 5 * Rate
		return
	}

	wet, dry := balance(p[r.mix])
	for i, v := range p {
		d := v - r.knobs[i]
		if whole := r.params[i].Max - r.params[i].Min; r.started && r.params[i].Choices == nil && max(d, -d) > 1e-4*whole {
			v = r.knobs[i] + 0.03*d
		}
		r.knobs[i] = v
	}
	if !r.started {
		r.started, r.wet.Value, r.dry.Value = true, wet, dry
		if r.pre >= 0 {
			r.at = r.knobs[r.pre] * Rate / 1000
		}
	}
	a, b := r.left[:n], r.right[:n]
	copy(a, l)
	copy(b, right)
	if r.pre >= 0 {
		to := r.at + min(max(r.knobs[r.pre]*Rate/1000-r.at, -0.5*float32(n)), 0.5*float32(n))
		for i, x := range [2][]float32{a, b} {
			r.line[i].Write(x)
			r.line[i].Read(x, r.at, to)
		}
		r.at = to
	}
	r.play(a, b, r.knobs, c)
	for i, hz := range [2]float32{r.knobs[r.low], r.knobs[r.high]} {
		if hz == r.cut[i] {
			continue
		}
		curve := [2]signal.Shape{signal.HighPass, signal.LowPass}[i].At(hz, 0.707, 0)
		for side := range r.cuts {
			if r.cut[i] == 0 {
				r.cuts[side][i].Set(curve)
			} else {
				r.cuts[side][i].Move(curve, n)
			}
		}
		r.cut[i] = hz
	}
	signal.Filter(a, &r.cuts[0][0], &r.cuts[0][1])
	signal.Filter(b, &r.cuts[1][0], &r.cuts[1][1])
	for i := range a {
		w, d := r.wet.Next(wet), r.dry.Next(dry)
		r.last = max(r.last, a[i], -a[i], b[i], -b[i])
		l[i] = d*l[i] + w*a[i]
		right[i] = d*right[i] + w*b[i]
	}
}

func init() {
	registerSpace("reverb", "Hall", "A long, warm concert hall", newHall,
		percentKnob("size", "Size", 0, 70),
		// longer would still ring after the 30 s that a tail may take
		secondsKnob("decay", "Decay", 0.4, 10, 3),
		Param{Name: "bass", Title: "Bass", Unit: "x", Min: 0.25, Max: 3, Default: 1.4, Log: true},
		percentKnob("damping", "Damping", 0, 40),
		percentKnob("diffusion", "Diffusion", 0, 80),
		percentKnob("modulation", "Modulation", 0, 40),
		preKnob(25), lowKnob(80), highKnob(9000), mixKnob(50))
}

// A hall is long, warm and slow to build: its lines are long, its lows ring
// on longest, and its lines move.
type hall struct {
	first *diffuser
	tank  *tank
}

func newHall() space { return &hall{newDiffuser(47), newTank(38, 170)} }

func (h *hall) play(l, r, p []float32, _ *Context) {
	h.first.play(l, r, 0.0075*p[4])
	h.tank.play(l, r, tuning{size: 0.15 + 0.0085*p[0], decay: p[1], bass: p[2], damp: damping(p[3]),
		depth: moving(p[5]), rate: 1, blur: 0.006 * p[4]})
}

// damping returns the frequency above which a tail dies sooner, for a knob in
// percent.
func damping(percent float32) float32 { return 16000 * signal.Exp2(-0.045*percent) }

// moving returns how far the lines of a tank move, for a knob in percent.
func moving(percent float32) float32 { return deepest * percent * percent / 10000 }
