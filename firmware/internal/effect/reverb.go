package effect

import (
	"math"
	"slices"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// space is what makes a reverb its own: it turns left and right, up to slab frames,
// into their reverb alone. The knobs come smoothed.
type space interface {
	play(left, right, knobs []float32, context *Context)
}

// colored is a space whose tail goes through two filters of its own.
type colored interface{ color() [2]signal.Curve }

// steadied is a space that would be louder than the guitar behind some effects,
// as it plays one band of it or squeezes it.
type steadied interface{ steadied() *steadier }

// steadier keeps what a block makes about as loud as what goes in, over some seconds of
// playing: against that never below least nor above most.
type steadier struct{ least, most, in, out, gain float32 }

func newSteadier(least, most float32) *steadier {
	return &steadier{least: least, most: most, in: 0.001, out: 0.001, gain: 1}
}

// power is that of both sides together.
func power(left, right []float32) (sum float32) {
	for i, v := range left {
		sum += v*v + right[i]*right[i]
	}
	return sum / float32(len(left))
}

// play evens out left and right, of which the power was in before.
func (s *steadier) play(in float32, left, right []float32) {
	if in > 0.1*s.in { // not while it rings out
		part := float32(len(left)) / (1.5 * Rate)
		s.in += part * (in - s.in)
		s.out += part * (power(left, right) - s.out)
	}
	ratio := sqrt(s.in / s.out)
	gain := min(max(min(max(1, s.least*ratio), s.most*ratio), 0.3), 2)
	ramp(left, right, s.gain, gain)
	s.gain = gain
}

// registerSpace adds a reverb. Every one of them has the knobs mix, low and
// high, and most have pre-delay, which are taken care of here. The level in dB
// makes the reverb alone as loud as the guitar.
func registerSpace(name, title, about string, level float32, make func() space, parameters ...Parameter) {
	register(&Kind{Name: name, Title: title, Group: "reverb", About: about, Parameters: parameters,
		New: func() Block { return wide(newReverb(make(), signal.Gain(level), parameters)) }})
}

func secondsKnob(name, title string, least, most, normal float32) Parameter {
	return Parameter{Name: name, Title: title, Unit: "s", Min: least, Max: most, Default: normal, Log: true}
}

func preDelayKnob(normal float32) Parameter {
	return Parameter{Name: "pre-delay", Title: "Pre-delay", Unit: "ms", Max: 400, Default: normal}
}

func lowKnob(normal float32) Parameter {
	return lowCutKnob("low", 30, 1500, normal)
}

func highKnob(most, normal float32) Parameter {
	knob := highCutKnob("high", 300, most, normal)
	knob.OffMost = most == 12000 // no guitar is heard to lose what lies above; others are closed by their nature
	return knob
}

func mixKnob(normal float32) Parameter { return percentKnob("mix", "Mix", 0, normal) }

// blendOf returns the gains of the wet and the dry sound for a mix in percent.
// A reverb has other phases than the guitar, so their powers add up: these
// keep the sum as loud all the way.
func blendOf(percent float32) (wet, dry float32) {
	sine, cosine := math.Sincos(float64(percent) * math.Pi / 200)
	return float32(sine), float32(cosine)
}

type reverb struct {
	space
	level                    float32
	parameters               []Parameter
	preDelay, low, high, mix int // where their knobs are; preDelay may be -1
	damping                  int // may be -1
	knobs                    []float32
	started                  bool

	line     [2]*signal.Ring
	at       float32              // frames of the pre-delay
	cuts     [2][4]signal.Section // the low and the high cut, and the color
	cut      [2]float32           // Hz
	wet, dry signal.Smooth
	left     [slab]float32
	right    [slab]float32
	quiet    int
	last     float32
}

func newReverb(space space, level float32, parameters []Parameter) *reverb {
	index := func(name string) int {
		return slices.IndexFunc(parameters, func(parameter Parameter) bool { return parameter.Name == name })
	}
	reverb := &reverb{space: space, level: level, parameters: parameters, knobs: make([]float32, len(parameters)),
		preDelay: index("pre-delay"), low: index("low"), high: index("high"), mix: index("mix"), damping: index("damping")}
	if reverb.preDelay >= 0 {
		for i := range reverb.line {
			reverb.line[i] = signal.NewRing(0.4 * Rate)
		}
	}
	colors := [2]signal.Curve{{1}, {1}}
	if colored, ok := space.(colored); ok {
		colors = colored.color()
	}
	for side := range reverb.cuts {
		reverb.cuts[side][2].Set(colors[0])
		reverb.cuts[side][3].Set(colors[1])
	}
	return reverb
}

func (r *reverb) ProcessStereo(left, right, knobs []float32, context *Context) {
	for len(left) > 0 {
		n := min(len(left), slab)
		r.next(left[:n], right[:n], knobs, context)
		left, right = left[n:], right[n:]
	}
}

func (r *reverb) next(left, right, knobs []float32, context *Context) {
	count := len(left)
	// asleep once nothing has come in or out for longer than any space keeps
	// a sound to itself
	loud := r.last
	for i, v := range left {
		loud = max(loud, v, -v, right[i], -right[i])
	}
	r.last = 0
	if r.quiet += count; loud >= dust {
		r.quiet = 0
	} else if r.quiet > 5*Rate {
		r.quiet = 5 * Rate
		return
	}

	wet, dry := blendOf(knobs[r.mix])
	wet *= r.level
	for i, value := range knobs {
		d := value - r.knobs[i]
		if whole := r.parameters[i].Max - r.parameters[i].Min; r.started && r.parameters[i].Choices == nil && max(d, -d) > 1e-4*whole {
			value = r.knobs[i] + 0.03*d
		}
		r.knobs[i] = value
	}
	if !r.started {
		r.started, r.wet.Value, r.dry.Value = true, wet, dry
		if r.preDelay >= 0 {
			r.at = r.knobs[r.preDelay] * Rate / 1000
		}
	}
	wetLeft, wetRight := r.left[:count], r.right[:count]
	copy(wetLeft, left)
	copy(wetRight, right)
	if r.preDelay >= 0 {
		to := r.at + min(max(r.knobs[r.preDelay]*Rate/1000-r.at, -0.5*float32(count)), 0.5*float32(count))
		for i, samples := range [2][]float32{wetLeft, wetRight} {
			r.line[i].Write(samples)
			r.line[i].Read(samples, r.at, to)
		}
		r.at = to
	}
	r.play(wetLeft, wetRight, r.knobs, context)
	high := r.knobs[r.high]
	if r.damping >= 0 {
		high = min(high, muffled(r.knobs[r.damping]))
	}
	for i, frequency := range [2]float32{r.knobs[r.low], high} {
		if frequency == r.cut[i] {
			continue
		}
		curve := [2]signal.Shape{signal.HighPass, signal.LowPass}[i].At(frequency, 0.707, 0)
		for side := range r.cuts {
			if r.cut[i] == 0 {
				r.cuts[side][i].Set(curve)
			} else {
				r.cuts[side][i].Move(curve, count)
			}
		}
		r.cut[i] = frequency
	}
	for side, samples := range [2][]float32{wetLeft, wetRight} {
		cuts := &r.cuts[side]
		signal.Filter(samples, &cuts[0], &cuts[1], &cuts[2], &cuts[3])
	}
	if space, ok := r.space.(steadied); ok {
		space.steadied().play(power(left, right), wetLeft, wetRight)
	}
	for i := range wetLeft {
		w, d := r.wet.Next(wet), r.dry.Next(dry)
		r.last = max(r.last, wetLeft[i], -wetLeft[i], wetRight[i], -wetRight[i])
		left[i] = d*left[i] + w*wetLeft[i]
		right[i] = d*right[i] + w*wetRight[i]
	}
}

func init() {
	registerSpace("reverb", "Hall", "A long, warm concert hall", -4, newHall,
		percentKnob("size", "Size", 0, 80),
		secondsKnob("decay", "Decay", 0.3, 12, 6),
		Parameter{Name: "bass", Title: "Bass", Unit: "x", Min: 0.2, Max: 4, Default: 2, Log: true},
		percentKnob("damping", "Damping", 0, 12),
		percentKnob("diffusion", "Diffusion", 0, 80),
		percentKnob("modulation", "Modulation", 0, 25),
		preDelayKnob(40), lowKnob(70), highKnob(7000, 6000), mixKnob(74))
}

// A hall is long, warm and slow to build: its lines are long, its lows ring
// on longest, and its lines move. With bare walls it throws a few echoes that
// can be counted, in front of its tail. The more they diffuse, the more of
// those melt into the tail.
type hall struct {
	walls *crowd
	first *diffuser
	tank  *tank
	near  float32 // levels of the walls and of the tail
	far   float32
}

func newHall() space {
	return &hall{walls: newCrowd(5, 0.36), first: newDiffuser(47), tank: newTank(38, 170)}
}

// color is the wood and the velvet of the hall.
func (h *hall) color() [2]signal.Curve {
	return [2]signal.Curve{signal.LowShelf.At(260, 0.7, 4), signal.HighShelf.At(2500, 0.7, 3)}
}

func (h *hall) play(left, right, knobs []float32, _ *Context) {
	size, bare := knobs[0]/100, 1-knobs[4]/100
	bass := min(knobs[2], 30/knobs[1]) // an effect that is off rings for 30 s at most
	var first, second [slab]float32
	early := [2][]float32{first[:len(left)], second[:len(left)]}
	h.walls.turn((0.18 + 0.17*size) * Rate)
	h.walls.write(left, right, 0)
	h.walls.play(early[0], early[1], func(at float32) float32 { return 1 - 0.5*at })
	h.first.play(left, right, 0.0075*knobs[4], knobs[1])
	h.tank.play(left, right, tuning{size: 0.15 + 0.85*size, decay: knobs[1], bass: bass, damp: damping(knobs[3]),
		depth: moving(knobs[5]), rate: 1, blur: 0.006 * knobs[4]})
	near, far := 1.15*bare, 1-0.7*bare
	ramp(left, right, h.far, far)
	ramp(early[0], early[1], h.near, near)
	h.near, h.far = near, far
	for i := range left {
		left[i] += early[0][i]
		right[i] += early[1][i]
	}
}

// damping returns the frequency above which a tail dies sooner, for a knob in
// percent.
func damping(percent float32) float32 { return 16000 * signal.Exp2(-0.06*percent) }

// muffled returns the high cut of all of the reverb for the same knob, from its half on:
// the tail alone would only get shorter then, and leave the first echoes, which are bright.
func muffled(percent float32) float32 { return 12000 * signal.Exp2(-0.08*(percent-50)) }

// moving returns how far the lines of a tank move, for a knob in percent.
func moving(percent float32) float32 {
	part := percent / 100
	return deepest * part * part * (0.6 + 0.4*part)
}
