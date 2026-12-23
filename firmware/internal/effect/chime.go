package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "chime", Title: "Chime Amp", Group: "amplifier",
		About: "Chiming cleans that break up early, with a top cut",
		New:   func() Block { return newAmplifier(&chimeAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 62), percentKnob("bass", "Bass", 0, 35), percentKnob("treble", "Treble", 0, 65),
			percentKnob("cut", "Cut", 0, 30), percentKnob("master", "Master", 0, 60), levelParameter,
		}})
}

// chimeAmplifier is a British class A amp with its top boosted: it rings, and
// gives in softly.
var chimeAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 1.5, low: 60, high: 20000, up: 1.2, down: 1.8, cathode: 0.8, below: 250},
		{gain: 2, low: 40, high: 18000, up: 1.2, down: 1.8, cathode: 0.3, below: 90},
		{gain: 4, low: 40, high: 16000, up: 1.2, down: 1.2},
	},
	stack: &stackParts{1e6, 1e6, 25e3, 100e3, 50e-12, 22e-9, 22e-9}, after: 2,
	sag: 0.012, recover: 0.12, low: 200, high: 3050, resonance: 110, voice: [3]float32{-10.5, -6.5, 2}, middle: 1077, trim: -11.9,
	face: [4]speakerBell{{80, 2.5, 3.5}, {232, 0.7, 10.5}, {1458, 2.5, 6}, {3433, 0.8, 12}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.HighShelf, 1600, 0.7071, 7)
		amplifier.equalizer(knobs[1], 50, knobs[2])
		amplifier.presence(8 - 0.3*knobs[3])
		return amplifierSettings{gain: taper(knobs[0], -20, 22), bright: taper(knobs[0], -18, 16), corner: 1200, drive: amplifier.master(knobs[4], -16, 18),
			bias: 0.25, sag: 1.5, depth: 0.9, level: knobs[5] + levelled(knobs[0], 13.5, -7.6) + levelled(knobs[4], 9.9, -8.3)}
	},
}
