package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	semitones := func(name, title string, normal float32) Parameter {
		return Parameter{Name: name, Title: title, Unit: "semitones", Min: -24, Max: 24, Default: normal}
	}
	register(&Kind{Name: "bend", Title: "Pitch Bend", Group: "pitch",
		About: "Every pick swoops up an octave, chords and all",
		New:   newBend, Parameters: []Parameter{
			semitones("heel", "Heel", 0),
			semitones("toe", "Toe", 12),
			percentKnob("position", "Position", 0, 100).with("auto", 0).treadle(),
			switchKnob("auto", "On each pick", 1, "stay", "heel to toe", "toe to heel", "there and back"),
			Parameter{Name: "glide", Title: "Glide", Unit: "ms", Min: 20, Max: 1500, Default: 350, Log: true}.with("auto", 1, 2, 3),
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// treadle glides between two pitches, chords and all: as a foot on a treadle
// does, by the position knob, or by itself whenever a string is picked.
type treadle struct {
	tape      pitchTape
	voice     pitchVoice
	at        float32 // from 0, the heel, to 1, the toe
	way       float32 // from 0 to 1 since the pick
	onsets    int
	semitones signal.Smooth
	wet, dry  signal.Smooth
	started   bool
}

func newBend() Block {
	tape := newChordTape()
	return &treadle{tape: tape, voice: newPitchVoice(&tape), way: 1}
}

func (b *treadle) Process(samples, knobs []float32, _ *Context) {
	auto := int(knobs[3] + 0.5)
	step := 1000 / (knobs[4] * Rate)
	wet, dry := even(knobs[5])
	if !b.started {
		b.started = true
		b.at, b.wet.Value, b.dry.Value = knobs[2]/100, wet, dry
	}
	for i, in := range samples {
		b.tape.write(in)
		if b.onsets != b.tape.onsets {
			b.onsets, b.way = b.tape.onsets, 0
		}
		b.way = min(b.way+step, 1)
		switch auto {
		case 0:
			b.at = towards(b.at, knobs[2]/100, step)
		case 1:
			b.at = curve(b.way)
		case 2:
			b.at = 1 - curve(b.way)
		case 3:
			b.at = curve(1 - max(2*b.way-1, 1-2*b.way))
		}
		semitones := b.semitones.Next(knobs[0] + b.at*(knobs[1]-knobs[0]))
		samples[i] = b.dry.Next(dry)*in + b.wet.Next(wet)*b.voice.next(&b.tape, ratio(semitones))
	}
	b.tape.tune(ratio(max(knobs[0], knobs[1])))
}
