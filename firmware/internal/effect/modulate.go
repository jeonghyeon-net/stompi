package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// sweepSync is the switch that lets a rate follow the tempo.
var sweepSync = Parameter{Name: "sync", Title: "Sync", Choices: Notes, Max: float32(len(Notes) - 1)}

func sweepRate(least, most, normal float32) Parameter {
	return Parameter{Name: "rate", Title: "Rate", Unit: "Hz", Min: least, Max: most, Default: normal, Log: true}
}

func percentKnob(name, title string, least, normal float32) Parameter {
	return Parameter{Name: name, Title: title, Unit: "%", Min: least, Max: 100, Default: normal}
}

func switchKnob(name, title string, normal float32, choices ...string) Parameter {
	return Parameter{Name: name, Title: title, Choices: choices, Max: float32(len(choices) - 1), Default: normal}
}

// oscillator is a slow oscillator that runs at the rate knob or, with a note on the
// sync switch, once a note at the tempo. Its rate glides and its phase never
// jumps, so neither a turned knob nor a new tempo clicks.
type oscillator struct {
	signal.Oscillator
	frequency signal.Smooth
}

func newOscillator(frequency float32) oscillator {
	return oscillator{frequency: signal.Smooth{Value: frequency}}
}

// sweepTarget returns the rate to run at.
func sweepTarget(frequency, sync float32, context *Context) float32 {
	if s := Seconds(sync, context); s > 0 {
		return 1 / s
	}
	return frequency
}

// next moves a frame on towards a rate and returns the phase.
func (l *oscillator) next(frequency float32) float32 { return l.Next(l.frequency.Next(frequency)) }

// span is how many frames the sweeps take at a time: what they move is worked
// out once a span and goes there in a straight line.
const span = 16

// span moves on by so many frames and returns the phase.
func (l *oscillator) span(frequency float32, count int) float32 {
	l.frequency.Value += easing * (frequency - l.frequency.Value)
	return l.Next(l.frequency.Value * float32(count))
}

// easing is what signal.Smooth does in a span.
const easing = 0.0315

// slide goes from value to value in straight lines.
type slide struct{ now, step float32 }

func (r *slide) to(value float32, count int) { r.step = (value - r.now) / float32(count) }

func (r *slide) next() float32 {
	r.now += r.step
	return r.now
}

// mixer mixes a dry and a wet sound at levels that slide.
type mixer struct{ dry, wet slide }

func (m *mixer) to(dry, wet float32, count int) {
	m.dry.to(dry, count)
	m.wet.to(wet, count)
}

func (m *mixer) next(dry, wet float32) float32 { return dry*m.dry.next() + wet*m.wet.next() }

// eased are the values of the knobs, a span at a time. They take some 10 ms to
// where they are turned and start gently, so that a switch may go through it too.
type eased struct {
	first, second [12]float32
	ready         bool
}

func (e *eased) span(knobs []float32) *[12]float32 {
	if !e.ready {
		copy(e.first[:], knobs)
		e.second = e.first
		e.ready = true
	}
	for i, v := range knobs {
		e.first[i] += 2 * easing * (v - e.first[i])
		e.second[i] += 2 * easing * (e.first[i] - e.second[i])
	}
	return &e.second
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
func spreadKnob(normal float32) Parameter { return percentKnob("spread", "Spread", 0, normal) }

func toneKnob(normal float32) Parameter {
	return Parameter{Name: "tone", Title: "Tone", Unit: "Hz", Min: 200, Max: 16000, Default: normal, Log: true}
}

func lowCutKnob(normal float32) Parameter {
	return Parameter{Name: "cut", Title: "Low cut", Unit: "Hz", Min: 20, Max: 3000, Default: normal, Log: true}
}

// tint keeps what is between a low cut and a tone knob.
type tint struct{ low, high, higher signal.OnePole }

func (b *tint) tune(cut, tone float32) {
	b.low.Tune(tone)
	b.high.Tune(cut)
	b.higher.Tune(cut)
}

func (b *tint) process(sample float32) float32 {
	sample, _ = b.low.Process(sample)
	_, sample = b.high.Process(sample)
	_, sample = b.higher.Process(sample)
	return sample
}

// equal returns the levels of the dry and the wet sound at a mix from 0 to 1
// which keep the power, for a wet sound as much unlike the dry as like it.
func equal(mix float32) (dry, wet float32) {
	return signal.Sine(0.25 + 0.25*mix), signal.Sine(0.25 * mix)
}

// combLevel is the level at which a sound mixed with a copy of itself that is fed
// back keeps its power: the peaks grow with the feedback, more than the notches
// take away.
func combLevel(mix, feedback float32) float32 {
	return 1 / float32(math.Sqrt(float64((1-mix)*(1-mix)+mix*mix/(1-feedback*feedback))))
}

// lamp follows the light of a bulb that a slow oscillator drives, as a photo resistor
// does: quick to brighten, slow to dim, in parts of a period.
type lamp struct{ level float32 }

func (l *lamp) next(light, frequency float32) float32 {
	k := 7 * frequency / Rate
	if light > l.level {
		k = 40 * frequency / Rate
	}
	l.level += min(k, 1) * (light - l.level)
	return l.level
}

// crossfade moves from one setting of a switch to the next over 10 ms, while
// both run, so that a switch does not click.
type crossfade struct {
	from, to int
	part     float32
}

func newCrossfade(value float32) crossfade {
	i := int(value + 0.5)
	return crossfade{from: i, to: i, part: 1}
}

// set takes the switch at the start of a block. A change waits for the fade
// before it.
func (c *crossfade) set(value float32) {
	if i := int(value + 0.5); i != c.to && c.part >= 1 {
		c.from, c.to, c.part = c.to, i, 0
	}
}

// next moves a frame on and returns the weight of to against from.
func (c *crossfade) next() float32 {
	if c.part < 1 {
		c.part = min(c.part+1.0/fade, 1)
	}
	return curve(c.part)
}

// halfKnob is how much of a period its first half takes.
var halfKnob = Parameter{Name: "width", Title: "Width", Unit: "%", Min: 10, Max: 90, Default: 50}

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

// beyond is what the end of a knob adds, from 0 to 1, to one that is as it was at
// its default.
func beyond(value, normal float32) float32 { return value * (value - normal) / (1 - normal) }

// distance is how much more the sides differ than they do by themselves. Both of
// them added up stay the same.
type distance struct{ more slide }

func (d *distance) process(left, right []float32, more float32) {
	if max(more, -more, d.more.now, -d.more.now) < 1e-4 {
		return // at the default there is nothing to do
	}
	d.more.to(more, len(left))
	ramp := d.more // a copy is quicker
	right = right[:len(left)]
	for i, a := range left {
		b := right[i]
		side := 0.5 * ramp.next() * (a - b)
		left[i], right[i] = a+side, b-side
	}
	d.more = ramp
}

// blend blends dry and wet, with mix from 0 to 1.
func blend(dry, wet, mix float32) float32 { return dry + mix*(wet-dry) }
