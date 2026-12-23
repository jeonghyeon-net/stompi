package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	cents := func(name, title string, normal float32) Parameter {
		return Parameter{Name: name, Title: title, Unit: "cents", Max: 100, Default: normal}
	}
	late := func(name, title string, normal float32) Parameter {
		return Parameter{Name: name, Title: title, Unit: "ms", Max: 200, Default: normal}
	}
	register(&Kind{Name: "detune", Title: "Doubler", Group: "pitch",
		About: "Two more guitarists play along, a little late and out of tune",
		New:   func() Block { return wide(newDetune()) },
		Parameters: []Parameter{
			cents("left", "Left flat", 28),
			cents("right", "Right sharp", 24),
			late("late", "Left delay", 30),
			late("later", "Right delay", 60),
			percentKnob("mix", "Mix", 0, 42),
		}})
}

// detune doubles the guitar with two more players, one to each side, who hear each
// other. The left one has a dark guitar and plays flat, the right one a bright guitar
// and sharp. No two picks of theirs are as late or as far out of tune, and they pick
// more softly, so that the hand of the player always leads.
type detune struct {
	players  [2]player
	body     signal.StateVariable // which the bright guitar lacks
	wet, dry signal.Smooth
}

type player struct {
	tape            pitchTape
	head            pitchHead
	line            *signal.Delay
	pickup          signal.StateVariable
	cents, late     signal.Smooth
	onsets          int
	dice            dice
	last, now, turn float32 // how late at the last pick and at this one, against the knob, and the way between
	tune            float32 // how far out of tune, against the knob
	loud, force     float32 // now, and as this pick has it
	swell           float32 // since the pick, up to 1
}

func newDetune() *detune {
	detune := &detune{}
	for i := range detune.players {
		detune.players[i] = player{tape: newPitchTape(), line: signal.NewDelay(Rate * 290 / 1000), dice: dice(5 + i), last: 1, now: 1, turn: 1, tune: 1, loud: 1, force: 1}
	}
	detune.players[0].pickup.Tune(800, 1.4)
	detune.players[1].pickup.Tune(3400, 1.3)
	detune.body.Tune(480, 0.7)
	return detune
}

func (p *player) next(sample, cents, late float32) float32 {
	p.tape.write(sample)
	if p.onsets != p.tape.onsets {
		p.onsets = p.tape.onsets
		p.last, p.now, p.turn = blend(p.last, p.now, curve(p.turn)), 1+0.2*p.dice.next(), 0
		p.tune = 1 + 0.4*p.dice.next()
		p.force = 1 + 0.2*p.dice.next()
		p.swell = 0.4
	}
	p.swell += (1 - p.swell) / (0.12 * Rate)
	p.loud += 0.01 * (p.force*p.swell - p.loud)
	p.line.Write(p.loud * p.head.next(&p.tape, ratio(p.cents.Next(cents*p.tune)/100)))
	p.late.Value += 0.0003 * (late - p.late.Value)
	if p.turn >= 1 {
		return p.line.Read(p.late.Value*p.now + 1)
	}
	p.turn = min(p.turn+1.0/(0.015*Rate), 1)
	return blend(p.line.Read(p.late.Value*p.last+1), p.line.Read(p.late.Value*p.now+1), curve(p.turn))
}

func (d *detune) ProcessStereo(left, right, knobs []float32, _ *Context) {
	wet, dry := even(knobs[4])
	dry = float32(math.Sqrt(float64(dry)))
	even := 1 - 0.15*wet // three are louder than one
	wet, dry = even*wet, even*dry
	for i := range left {
		w, n := d.wet.Next(wet), d.dry.Next(dry)
		dark := d.players[0].next(left[i], -knobs[0], knobs[2]*Rate/1000)
		low, band, _ := d.players[0].pickup.Process(dark)
		dark = 1.5*low + 0.8*band
		bright := d.players[1].next(right[i], knobs[1], knobs[3]*Rate/1000)
		_, _, high := d.body.Process(bright)
		_, band, _ = d.players[1].pickup.Process(high)
		bright = 1.7*high + 2*band
		left[i] = n*left[i] + 0.68*w*(1.1*dark+0.55*bright)
		right[i] = n*right[i] + 0.68*w*(1.15*bright+0.45*dark)
	}
}
