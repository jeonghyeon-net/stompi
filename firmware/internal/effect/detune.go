package effect

import (
	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	cents := func(name, title string, normal float32) Parameter {
		return Parameter{Name: name, Title: title, Unit: "cents", Max: 80, Default: normal}
	}
	late := func(name, title string, normal float32) Parameter {
		return Parameter{Name: name, Title: title, Unit: "ms", Max: 200, Default: normal}
	}
	register(&Kind{Name: "detune", Title: "Doubler", Group: "pitch",
		About: "Two more guitarists play along, a little late and out of tune",
		New:   func() Block { return wide(newDetune()) },
		Parameters: []Parameter{
			cents("left", "Left flat", 22),
			cents("right", "Right sharp", 18),
			late("late", "Left delay", 45),
			late("later", "Right delay", 95),
			percentKnob("mix", "Mix", 0, 75),
		}})
}

// detune doubles the guitar with two more players, one to each side, who hear each
// other. The left one has a dark guitar and plays flat, the right one a bright guitar
// and sharp. No two picks of theirs are as late or as far out of tune.
type detune struct {
	players  [2]player
	wet, dry signal.Smooth
}

type player struct {
	tape           pitchTape
	head           pitchHead
	line           *signal.Delay
	cents, late    signal.Smooth
	onsets         int
	dice           dice
	last, now, new float32 // how late, against the knob
	loud, force    float32
	tune           float32 // and how far out of tune
	pickup, body   signal.StateVariable
}

func newDetune() *detune {
	detune := &detune{}
	for i := range detune.players {
		detune.players[i] = player{tape: newPitchTape(), line: signal.NewDelay(Rate * 290 / 1000), dice: dice(5 + i), last: 1, now: 1, new: 1, tune: 1, loud: 1, force: 1}
	}
	detune.players[0].pickup.Tune(900, 1.2)
	detune.players[0].body.Tune(220, 0.8)
	detune.players[1].pickup.Tune(3400, 1.3)
	detune.players[1].body.Tune(700, 0.7)
	return detune
}

func (p *player) next(sample, cents, late float32) float32 {
	p.tape.write(sample)
	if p.onsets != p.tape.onsets {
		p.onsets = p.tape.onsets
		p.last, p.now, p.new = blend(p.last, p.now, curve(p.new)), 1+0.4*p.dice.next(), 0
		p.tune = 1 + 0.4*p.dice.next()
		p.force = 1 + 0.4*p.dice.next()
	}
	p.loud += 0.01 * (p.force - p.loud)
	p.line.Write(p.loud * p.head.next(&p.tape, ratio(p.cents.Next(cents*p.tune)/100)))
	p.late.Value += 0.0003 * (late - p.late.Value)
	if p.new >= 1 {
		return p.line.Read(p.late.Value*p.now + 1)
	}
	p.new = min(p.new+1.0/(0.015*Rate), 1)
	return blend(p.line.Read(p.late.Value*p.last+1), p.line.Read(p.late.Value*p.now+1), curve(p.new))
}

func (d *detune) ProcessStereo(left, right, knobs []float32, _ *Context) {
	wet, dry := even(knobs[4])
	for i := range left {
		w, n := d.wet.Next(wet), d.dry.Next(dry)
		dark := d.players[0].next(left[i], -knobs[0], knobs[2]*Rate/1000)
		low, band, _ := d.players[0].pickup.Process(dark)
		dark = low + 0.4*band
		bright := d.players[1].next(right[i], knobs[1], knobs[3]*Rate/1000)
		_, _, high := d.players[1].body.Process(bright)
		_, band, _ = d.players[1].pickup.Process(high)
		bright = 1.2*high + 1.6*band
		left[i] = n*left[i] + 0.9*w*(dark+0.6*bright)
		right[i] = n*right[i] + 0.9*w*(bright+0.6*dark)
	}
}
