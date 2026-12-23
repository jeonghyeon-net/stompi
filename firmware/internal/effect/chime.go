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
	sag: 0.012, recover: 0.12, low: 160, high: 2850, resonance: 110, voice: [3]float32{-9.5, -9.5, -2.5}, middle: 882, trim: -13.5,
	face: [4]speakerBell{{219, 1.3, 4}, {317, 0.8, 4.5}, {2600, 0.4, 5.5}, {3871, 1.0, 8.5}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.HighShelf, 1600, 0.7071, 7)
		amplifier.equalizer(knobs[1], 50, knobs[2])
		amplifier.presence(8 - 0.3*knobs[3])
		return amplifierSettings{gain: taper(knobs[0], -20, 22), bright: taper(knobs[0], -18, 16), corner: 1200, drive: amplifier.master(knobs[4], -16, 18),
			bias: 0.25, sag: 1.5, depth: 0.9, level: knobs[5] + levelled(knobs[0], 13.0, -2.7) + levelled(knobs[4], 8.9, -0.3)}
	},
}
