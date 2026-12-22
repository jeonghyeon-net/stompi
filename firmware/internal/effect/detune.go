package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	cents := func(name, title string, normal float32) Param {
		return Param{Name: name, Title: title, Unit: "cents", Max: 30, Default: normal}
	}
	late := func(name, title string, normal float32) Param {
		return Param{Name: name, Title: title, Unit: "ms", Max: 150, Default: normal}
	}
	register(&Kind{Name: "detune", Title: "Doubler", Group: "pitch",
		About: "Two more of you, slightly out of tune",
		New:   func() Block { return wide(newDetune()) },
		Params: []Param{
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
	d := &detune{}
	for i := range d.sides {
		d.sides[i].tape = newPitchTape()
		d.sides[i].line = signal.NewDelay(Rate * 150 / 1000)
	}
	return d
}

func (d *doubler) next(x, cents, late float32) float32 {
	d.tape.write(x)
	d.line.Write(d.head.next(&d.tape, ratio(d.cents.Next(cents)/100)))
	d.late.Value += 0.0003 * (late - d.late.Value)
	return d.line.Read(d.late.Value)
}

func (d *detune) ProcessStereo(l, r, p []float32, _ *Context) {
	wet, dry := balance(p[4])
	for i := range l {
		w, n := d.wet.Next(wet), d.dry.Next(dry)
		l[i] = n*l[i] + w*d.sides[0].next(l[i], -p[0], p[2]*Rate/1000+1)
		r[i] = n*r[i] + w*d.sides[1].next(r[i], p[1], p[3]*Rate/1000+1)
	}
}
