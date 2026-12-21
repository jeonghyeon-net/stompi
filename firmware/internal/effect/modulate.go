package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/dsp"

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
	dsp.LFO
	hz dsp.Smooth
}

func newLFO(hz float32) lfo { return lfo{hz: dsp.Smooth{Value: hz}} }

// sweepTarget returns the rate to run at.
func sweepTarget(hz, sync float32, c *Context) float32 {
	if s := Seconds(sync, c); s > 0 {
		return 1 / s
	}
	return hz
}

// next moves a frame on towards a rate and returns the phase.
func (l *lfo) next(hz float32) float32 { return l.Next(l.hz.Next(hz)) }

// lamp follows the light of a bulb that an LFO drives, as a photo resistor
// does: quick to brighten, slow to dim, in parts of a period.
type lamp struct{ level float32 }

func (l *lamp) next(light, hz float32) float32 {
	k := 12 * hz / Rate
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

// blend blends dry and wet, with mix from 0 to 1.
func blend(dry, wet, m float32) float32 { return dry + m*(wet-dry) }
