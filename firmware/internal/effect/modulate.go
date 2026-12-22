package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

// sweepSync is the switch that lets a rate follow the tempo.
var sweepSync = Param{Name: "sync", Title: "Sync", Choices: Notes, Max: float32(len(Notes) - 1)}

func sweepRate(least, most, normal float32) Param {
	return Param{Name: "rate", Title: "Rate", Unit: "Hz", Min: least, Max: most, Default: normal, Log: true}
}

func percentKnob(name, title string, least, normal float32) Param {
	return Param{Name: name, Title: title, Unit: "%", Min: least, Max: 100, Default: normal}
}

func switchKnob(name, title string, normal float32, c ...string) Param {
	return Param{Name: name, Title: title, Choices: c, Max: float32(len(c) - 1), Default: normal}
}

// lfo is a slow oscillator that runs at the rate knob or, with a note on the
// sync switch, once a note at the tempo. Its rate glides and its phase never
// jumps, so neither a turned knob nor a new tempo clicks.
type lfo struct {
	signal.Oscillator
	hz signal.Smooth
}

func newLFO(hz float32) lfo { return lfo{hz: signal.Smooth{Value: hz}} }

// sweepTarget returns the rate to run at.
func sweepTarget(hz, sync float32, c *Context) float32 {
	if s := Seconds(sync, c); s > 0 {
		return 1 / s
	}
	return hz
}

// next moves a frame on towards a rate and returns the phase.
func (l *lfo) next(hz float32) float32 { return l.Next(l.hz.Next(hz)) }

// span is how many frames the sweeps take at a time: what they move is worked
// out once a span and goes there in a straight line.
const span = 16

// span moves n frames on and returns the phase.
func (l *lfo) span(hz float32, n int) float32 {
	l.hz.Value += easing * (hz - l.hz.Value)
	return l.Next(l.hz.Value * float32(n))
}

// easing is what signal.Smooth does in a span.
const easing = 0.0315

// slide goes from value to value in straight lines.
type slide struct{ now, step float32 }

func (r *slide) to(v float32, n int) { r.step = (v - r.now) / float32(n) }

func (r *slide) next() float32 {
	r.now += r.step
	return r.now
}

// mixer mixes a dry and a wet sound at levels that slide.
type mixer struct{ dry, wet slide }

func (m *mixer) to(dry, wet float32, n int) {
	m.dry.to(dry, n)
	m.wet.to(wet, n)
}

func (m *mixer) next(dry, wet float32) float32 { return dry*m.dry.next() + wet*m.wet.next() }

// eased are the values of the knobs, a span at a time. They take some 10 ms to
// where they are turned and start gently, so that a switch may go through it too.
type eased struct {
	first, v [12]float32
	ready    bool
}

func (e *eased) span(p []float32) *[12]float32 {
	if !e.ready {
		copy(e.first[:], p)
		e.v = e.first
		e.ready = true
	}
	for i, v := range p {
		e.first[i] += 2 * easing * (v - e.first[i])
		e.v[i] += 2 * easing * (e.first[i] - e.v[i])
	}
	return &e.v
}

// creep takes a delay to where its knob is in about 100 ms, a span at a time,
// so that turning it bends the pitch smoothly.
type creep [2]float32

func (c *creep) span(to float32) float32 {
	if c[1] == 0 {
		c[0], c[1] = to, to
	}
	c[0] += 0.0064 * (to - c[0])
	c[1] += 0.0064 * (c[0] - c[1])
	return c[1]
}

// spreadKnob is how far apart the sides are: at 100% the sweep of the right is
// half a turn behind the left, and the delays are longer there.
func spreadKnob(normal float32) Param { return percentKnob("spread", "Spread", 0, normal) }

func toneKnob(normal float32) Param {
	return Param{Name: "tone", Title: "Tone", Unit: "Hz", Min: 200, Max: 16000, Default: normal, Log: true}
}

func lowCutKnob(normal float32) Param {
	return Param{Name: "cut", Title: "Low cut", Unit: "Hz", Min: 20, Max: 3000, Default: normal, Log: true}
}

// tint keeps what is between a low cut and a tone knob.
type tint struct{ low, high, higher signal.OnePole }

func (b *tint) tune(cut, tone float32) {
	b.low.Tune(tone)
	b.high.Tune(cut)
	b.higher.Tune(cut)
}

func (b *tint) process(x float32) float32 {
	x, _ = b.low.Process(x)
	_, x = b.high.Process(x)
	_, x = b.higher.Process(x)
	return x
}

// equal returns the levels of the dry and the wet sound at a mix from 0 to 1
// which keep the power, for a wet sound as much unlike the dry as like it.
func equal(mix float32) (dry, wet float32) {
	return signal.Sine(0.25 + 0.25*mix), signal.Sine(0.25 * mix)
}

// lamp follows the light of a bulb that an LFO drives, as a photo resistor
// does: quick to brighten, slow to dim, in parts of a period.
type lamp struct{ level float32 }

func (l *lamp) next(light, hz float32) float32 {
	k := 7 * hz / Rate
	if light > l.level {
		k = 40 * hz / Rate
	}
	l.level += min(k, 1) * (light - l.level)
	return l.level
}

// crossfade moves from one setting of a switch to the next over 10 ms, while
// both run, so that a switch does not click.
type crossfade struct {
	from, to int
	t        float32
}

func newCrossfade(v float32) crossfade { i := int(v + 0.5); return crossfade{from: i, to: i, t: 1} }

// set takes the switch at the start of a block. A change waits for the fade
// before it.
func (c *crossfade) set(v float32) {
	if i := int(v + 0.5); i != c.to && c.t >= 1 {
		c.from, c.to, c.t = c.to, i, 0
	}
}

// next moves a frame on and returns the weight of to against from.
func (c *crossfade) next() float32 {
	if c.t < 1 {
		c.t = min(c.t+1.0/fade, 1)
	}
	return curve(c.t)
}

// halfKnob is how much of a period its first half takes.
var halfKnob = Param{Name: "width", Title: "Width", Unit: "%", Min: 10, Max: 90, Default: 50}

// bent moves the middle of a period from a half to at.
func bent(phase, at float32) float32 {
	if phase >= 1 {
		phase--
	}
	if phase < at {
		return 0.5 * phase / at
	}
	return 0.5 + 0.5*(phase-at)/(1-at)
}

// blend blends dry and wet, with mix from 0 to 1.
func blend(dry, wet, m float32) float32 { return dry + m*(wet-dry) }
