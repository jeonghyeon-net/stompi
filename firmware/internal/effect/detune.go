package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	cents := func(name, title string, normal float32) Parameter {
		return Parameter{Name: name, Title: title, Unit: "cents", Max: 30, Default: normal}
	}
	late := func(name, title string, normal float32) Parameter {
		return Parameter{Name: name, Title: title, Unit: "ms", Max: 150, Default: normal}
	}
	register(&Kind{Name: "detune", Title: "Doubler", Group: "pitch",
		About: "Two more of you, slightly out of tune",
		New:   func() Block { return wide(newDetune()) },
		Parameters: []Parameter{
			cents("left", "Left flat", 12),
			cents("right", "Right sharp", 12),
			late("late", "Left delay", 19),
			late("later", "Right delay", 37),
			percentKnob("mix", "Mix", 0, 70),
		}})
}

// detune doubles the guitar with a player on each side, each a little out of
// tune and late, steadily, without the sway of a chorus.
type detune struct {
	sides    [2]doubler
	wet, dry signal.Smooth
}

type doubler struct {
	tape        pitchTape
	head        pitchHead
	line        *signal.Delay
	cents, late signal.Smooth
}

func newDetune() *detune {
	detune := &detune{}
	for i := range detune.sides {
		detune.sides[i].tape = newPitchTape()
		detune.sides[i].line = signal.NewDelay(Rate * 150 / 1000)
	}
	return detune
}

func (d *doubler) next(sample, cents, late float32) float32 {
	d.tape.write(sample)
	d.line.Write(d.head.next(&d.tape, ratio(d.cents.Next(cents)/100)))
	d.late.Value += 0.0003 * (late - d.late.Value)
	return d.line.Read(d.late.Value)
}

func (d *detune) ProcessStereo(left, right, knobs []float32, _ *Context) {
	wet, dry := balance(knobs[4])
	for i := range left {
		w, n := d.wet.Next(wet), d.dry.Next(dry)
		left[i] = n*left[i] + w*d.sides[0].next(left[i], -knobs[0], knobs[2]*Rate/1000+1)
		right[i] = n*right[i] + w*d.sides[1].next(right[i], knobs[1], knobs[3]*Rate/1000+1)
	}
}
