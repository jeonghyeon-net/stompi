package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "solid", Title: "Solid-State Amp", Group: "amplifier",
		About: "Fast, dry cleans and a distortion of its own",
		New:   newSolid,
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 38), brightSwitch(0),
			percentKnob("bass", "Bass", 0, 60), percentKnob("middle", "Middle", 0, 60), percentKnob("treble", "Treble", 0, 45),
			percentKnob("distortion", "Distortion", 0, 0), levelParameter,
		}})
}

// solid has no tubes to round off what a pick does: it jumps out of the note, less so
// the more the transistors have to give.
type solid struct {
	*amplifier
	quick, slow signal.Envelope
	snap        ease
	lift        float32
}

func newSolid() Block {
	solid := &solid{amplifier: newAmplifier(&solidAmplifier)}
	solid.quick.Times(0.001, 0.03)
	solid.slow.Times(0.03, 0.3)
	return solid
}

func (s *solid) Process(samples, knobs []float32, context *Context) {
	soft := pace(1)
	for i, v := range samples {
		ahead := s.quick.Next(v)/(s.slow.Next(v)+1e-3) - 1.5 // which no steady note is
		s.lift += soft * (min(max(ahead, 0), 1.2) - s.lift)
		samples[i] = v * (1 + s.snap.next(min(1-knobs[0]/100, 0.6))*2*s.lift)
	}
	s.amplifier.Process(samples, knobs, context)
}

// solidAmplifier has transistors, for quick playing: full lows, hollow middles and clean at
// any level, until its distortion buzzes.
var solidAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 1, low: 10, high: 20000, up: 1, down: 1},
		{gain: 3, low: 15, high: 20000, up: 2, down: 2},
	},
	stack: &stackParts{250e3, 250e3, 25e3, 56e3, 330e-12, 100e-9, 47e-9}, after: 1,
	sag: 0.01, recover: 0.1, low: 45, high: 10450, resonance: 75, voice: [3]float32{-0.5, 2, 3}, middle: 1330, clean: true, trim: -22.8,
	face: [4]amplifierBell{{190, 1.1, -2.5}, {560, 1.5, 1.5}, {1400, 1.5, 3.5}, {7300, 1.2, 2.5}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.HighShelf, 2500, 0.7071, 14)
		amplifier.equalizer(knobs[2], knobs[3], knobs[4])
		gain := taper(knobs[5], -6, 44)
		return amplifierSettings{gain: gain, bright: 4 * knobs[1] * gain, corner: 2500, drive: taper(knobs[0], 1, 39), depth: 0.3,
			level: knobs[6] + 0.056*(knobs[4]-45) + 0.029*(knobs[3]-60) - 4*knobs[1] + levelled(knobs[5], 9.7, -0.3) + levelled(knobs[0], 10.9, -8.0)}
	},
}
