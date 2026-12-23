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
}

func newSolid() Block {
	solid := &solid{amplifier: newAmplifier(&solidAmplifier)}
	solid.quick.Times(0.0005, 0.02)
	solid.slow.Times(0.03, 0.12)
	return solid
}

func (s *solid) Process(samples, knobs []float32, context *Context) {
	for i, v := range samples {
		ahead := s.quick.Next(v)/(s.slow.Next(v)+1e-3) - 1
		samples[i] = v * (1 + s.snap.next(1-knobs[0]/100)*2*min(max(ahead, 0), 2))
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
	sag: 0.01, recover: 0.1, low: 160, high: 13250, resonance: 75, voice: [3]float32{5.5, 10, 3.5}, middle: 1186, trim: -27.5,
	face: [4]speakerBell{{181, 2.1, -4.5}, {302, 1.4, -3.5}, {848, 2.1, -2.5}, {6281, 0.9, 5.5}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.HighShelf, 2500, 0.7071, 14)
		amplifier.equalizer(knobs[2], knobs[3], knobs[4])
		gain := taper(knobs[5], -6, 44)
		return amplifierSettings{gain: gain, bright: 4 * knobs[1] * gain, corner: 2500, drive: taper(knobs[0], -4, 34), depth: 0.3,
			level: knobs[6] + levelled(knobs[5], 9.9, -0.1) + levelled(knobs[0], 11.9, -6.3)}
	},
}
