package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/dsp"
)

func init() {
	register(&Kind{Name: "delay", Title: "Delay", Group: "delay", New: newDelay, Params: []Param{
		{Name: "mode", Title: "Mode", Max: 2, Default: 1, Choices: []string{"digital", "analog", "tape"}},
		{Name: "time", Title: "Time", Unit: "ms", Min: 20, Max: 2000, Default: 400, Log: true},
		{Name: "sync", Title: "Sync", Max: float32(len(Notes) - 1), Choices: Notes},
		{Name: "feedback", Title: "Feedback", Unit: "%", Max: 100, Default: 35},
		{Name: "mix", Title: "Mix", Unit: "%", Max: 100, Default: 30},
		{Name: "low", Title: "Low cut", Unit: "Hz", Min: 20, Max: 500, Default: 80, Log: true},
		{Name: "high", Title: "High cut", Unit: "Hz", Min: 1000, Max: 20000, Default: 8000, Log: true},
	}})
}

const (
	longestDelay = 2.0 // seconds of the time knob, and of a synced time, halved until it fits
	// ringing is the longest that repeats may take to fall by 60 dB: at full
	// feedback long times repeat more quietly, so that nothing rings on for ever.
	ringing   = 20.0
	crossfade = Rate / 25 // frames for a digital time change
)

// character is what each mode does to the repeats.
var character = [3]struct {
	dark, drive, bias, analog, wow, flutter, bump float32
}{
	{dark: 20000, drive: 0.5},
	{dark: 2800, drive: 1.3, analog: 0.4e-3 * Rate},
	{dark: 5000, drive: 2, bias: 0.15, wow: 0.45e-3 * Rate, flutter: 0.012e-3 * Rate, bump: 1},
}

// delay repeats the sound. Digital repeats it as it was and changes its time
// by a crossfade of two read heads; analog darkens and saturates the repeats
// and glides to a new time, bending the pitch as a bucket brigade does; tape
// adds wow and flutter that wander, saturation with a bias and a head bump.
type delay struct {
	line    *dsp.Delay
	head    [2]float32 // frames back of the two read heads
	active  int
	fade    float32 // from the active head to the other, or 0
	started bool

	low, high          dsp.SVF
	lowHz, highHz      float32 // log2, smoothed
	dark               dsp.OnePole
	drive, bias        float32
	analog, wow, bump  dsp.Smooth // depths, following the mode
	flutter            dsp.Smooth
	feedback, wet, dry dsp.Smooth
	slow, fast, chorus dsp.LFO
	drift              drift
	headBump           dsp.Biquad
	block              dsp.DCBlocker
	rest               rest
}

func newDelay() Block {
	d := &delay{line: dsp.NewDelay(4 * Rate), drift: drift{seed: 1}}
	d.headBump.Peak(100, 1, 2.5)
	d.rest.clear = d.line.Clear
	return d
}

func (d *delay) Process(x, p []float32, c *Context) {
	if d.rest.asleep(x) {
		return
	}
	mode := min(max(int(p[0]+0.5), 0), 2)
	seconds := p[1] / 1000
	if s := Seconds(p[2], c); s > 0 {
		for s > longestDelay {
			s /= 2
		}
		seconds = s
	}
	target := min(max(seconds, 0.002), longestDelay) * Rate
	gain := min(p[3]/100*0.98, float32(math.Pow(10, -3*float64(target)/(ringing*Rate))))
	wet, dry := balance(p[4])
	m := character[mode]

	if !d.started {
		d.started = true
		d.head[0] = float32(math.Round(float64(target)))
		d.lowHz, d.highHz = octaves(p[5]), octaves(p[6])
		d.drive = m.drive
		d.dry.Value = dry
	}
	d.lowHz += 0.1 * (octaves(p[5]) - d.lowHz)
	d.highHz += 0.1 * (octaves(p[6]) - d.highHz)
	d.low.Tune(hertz(d.lowHz), 0.707)
	d.high.Tune(hertz(d.highHz), 0.707)
	d.dark.Tune(m.dark)
	d.drive += 0.1 * (m.drive - d.drive)
	d.bias += 0.1 * (m.bias - d.bias)
	offset := dsp.Tanh(d.drive * d.bias)

	exact := float32(math.Round(float64(target)))
	if mode == 0 && d.fade == 0 && d.head[d.active] != exact {
		d.head[1-d.active] = exact
		d.fade = 1.0 / crossfade
	}
	var loud float32
	for i, in := range x {
		var mod float32
		if a := d.analog.Next(m.analog); a > 1e-3 {
			mod += a * (1 + dsp.Sine(d.chorus.Next(0.5)))
		}
		w, f := d.wow.Next(m.wow), d.flutter.Next(m.flutter)
		if w > 1e-3 {
			mod += w * (1 + 0.6*dsp.Sine(d.slow.Next(0.7)) + 0.4*d.drift.next())
			mod += f * (1 + dsp.Sine(d.fast.Next(9)))
		}
		y := d.read(d.head[d.active] + mod)
		if d.fade > 0 {
			t := curve(d.fade)
			y += t * (d.read(d.head[1-d.active]+mod) - y)
			if d.fade += 1.0 / crossfade; d.fade >= 1 {
				d.active, d.fade = 1-d.active, 0
			}
		} else if mode != 0 {
			// glide like a bucket brigade, never faster than half the pitch
			step := (target - d.head[d.active]) * (1.0 / (0.25 * Rate))
			d.head[d.active] += min(max(step, -0.5), 0.5)
		}

		s := in + d.feedback.Next(gain)*y
		_, _, s = d.low.Process(s)
		s, _, _ = d.high.Process(s)
		s, _ = d.dark.Process(s)
		s = (dsp.Tanh(d.drive*(s+d.bias)) - offset) / d.drive
		d.line.Write(s)

		loud = max(loud, y, -y)
		y = d.block.Process(y)
		if b := d.bump.Next(m.bump); b > 1e-3 {
			y += b * (d.headBump.Process(y) - y)
		}
		x[i] = d.dry.Next(dry)*in + d.wet.Next(wet)*y
	}
	d.rest.update(loud, len(x), 3*Rate)
}

// read returns the line from frames ago, counting the frame being written.
func (d *delay) read(frames float32) float32 { return d.line.Read(frames - 1) }

// balance returns the gains of the wet and the dry sound for a mix in percent:
// both are full in the middle.
func balance(percent float32) (wet, dry float32) {
	m := percent / 100
	return min(1, 2*m), min(1, 2-2*m)
}

func octaves(hz float32) float32 { return float32(math.Log2(float64(hz))) }
func hertz(v float32) float32    { return float32(math.Exp2(float64(v))) }

// drift wanders between random values, smoothly, a new one every half a
// second or so, so that tape wow is not a plain sine.
type drift struct {
	seed           uint32
	from, to, t, s float32
}

func (d *drift) next() float32 {
	d.t += d.s
	if d.t >= 1 {
		d.from, d.t = d.to, 0
		d.to = 2*d.random() - 1
		d.s = 1 / ((0.25 + 0.5*d.random()) * Rate)
	}
	return d.from + (d.to-d.from)*curve(d.t)
}

// random is a xor shift generator: cheap and enough for wandering.
func (d *drift) random() float32 {
	d.seed ^= d.seed << 13
	d.seed ^= d.seed >> 17
	d.seed ^= d.seed << 5
	return float32(d.seed>>8) / (1 << 24)
}

// rest lets a block with a tail stop working once its input and its output
// have been silent for a while: it forgets the dust left in its lines, which
// would otherwise sink into denormals, and costs nothing until a sound comes.
type rest struct {
	quiet  int
	sleeps bool
	in     float32
	clear  func()
}

const dust = 1e-7 // -140 dB

// asleep reports whether the block may skip this input.
func (r *rest) asleep(x []float32) bool {
	r.in = 0
	for _, v := range x {
		r.in = max(r.in, v, -v)
	}
	if r.sleeps && r.in < dust {
		return true
	}
	r.sleeps = false
	return false
}

// update counts the frames in which the input and the tail, at its loudest,
// were silent, and clears the block once they reach after.
func (r *rest) update(tail float32, frames, after int) {
	if max(r.in, tail) >= dust {
		r.quiet = 0
		return
	}
	if r.quiet += frames; r.quiet >= after && r.clear != nil {
		r.clear()
		r.quiet, r.sleeps = 0, true
	}
}
