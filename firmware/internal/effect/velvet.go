package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "velvet", Title: "Velvet Saturation", Group: "drive",
		About: "Tape and iron of a studio: thick, soft and glued",
		New:   func() Block { return &velvet{} },
		Parameters: []Parameter{percentKnob("drive", "Drive", 0, 50), percentKnob("iron", "Iron", 0, 50), percentKnob("tape", "Tape", 0, 50),
			levelParameter}})
}

// velvet bends the lows as the core of a transformer does, which fills up the
// sooner the lower the note, and the highs as tape does, which runs out of room
// for them first. After the curve most of what was lifted before it is taken
// down again.
type velvet struct {
	clipping
	iron, tape, less, soft section
	gain                   signal.Smooth
	bend                   uneven
}

func (v *velvet) Process(samples, knobs []float32, _ *Context) {
	iron, tape := 0.18*knobs[1], 0.2*knobs[2]
	v.iron.aim(signal.LowShelf, 250, 0.5, iron)
	v.tape.aim(signal.HighShelf, 1800, 0.5, tape)
	v.less.aim(signal.LowShelf, 250, 0.5, -0.5*iron)
	v.soft.aim(signal.HighShelf, 1800, 0.5, -1.2*tape)
	filtered(samples, &v.iron, &v.tape)
	v.gain.Scale(samples, turned(knobs[0], 2, 40))
	values := v.up(samples)
	v.bend.process(values, 0.25)
	v.down(samples, values)
	filtered(samples, &v.less, &v.soft)
	v.out(samples, knobs[3]-16-0.08*(knobs[0]-50))
}
