package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	semitones := func(name, title string, normal float32) Param {
		return Param{Name: name, Title: title, Unit: "semitones", Min: -24, Max: 24, Default: normal}
	}
	register(&Kind{Name: "bend", Title: "Pitch Bend", Group: "pitch",
		About: "Bends whole chords from heel to toe",
		New:   newBend, Params: []Param{
			semitones("heel", "Heel", 0),
			semitones("toe", "Toe", 12),
			percentKnob("position", "Position", 0, 0),
			switchKnob("auto", "On each pick", 3, "stay", "heel to toe", "toe to heel", "there and back"),
			{Name: "glide", Title: "Glide", Unit: "ms", Min: 20, Max: 1500, Default: 350, Log: true},
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// treadle glides between two pitches, chords and all: as a foot on a treadle
// does, by the position knob, or by itself whenever a string is picked.
type treadle struct {
	tape     pitchTape
	head     pitchHead
	at       float32 // from 0, the heel, to 1, the toe
	way      float32 // from 0 to 1 since the pick
	onsets   int
	semi     signal.Smooth
	wet, dry signal.Smooth
	started  bool
}

func newBend() Block { return &treadle{tape: newPitchTape(), way: 1} }

func (b *treadle) Process(x, p []float32, _ *Context) {
	auto := int(p[3] + 0.5)
	step := 1000 / (p[4] * Rate)
	wet, dry := balance(p[5])
	if !b.started {
		b.started = true
		b.at, b.wet.Value, b.dry.Value = p[2]/100, wet, dry
	}
	for i, in := range x {
		b.tape.write(in)
		if b.onsets != b.tape.onsets {
			b.onsets, b.way = b.tape.onsets, 0
		}
		b.way = min(b.way+step, 1)
		switch auto {
		case 0:
			b.at = towards(b.at, p[2]/100, step)
		case 1:
			b.at = curve(b.way)
		case 2:
			b.at = 1 - curve(b.way)
		case 3:
			b.at = curve(1 - max(2*b.way-1, 1-2*b.way))
		}
		semi := b.semi.Next(p[0] + b.at*(p[1]-p[0]))
		x[i] = b.dry.Next(dry)*in + b.wet.Next(wet)*b.head.next(&b.tape, ratio(semi))
	}
	b.tape.tune(ratio(max(p[0], p[1])))
}
