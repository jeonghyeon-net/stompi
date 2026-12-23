package effect

func init() {
	register(&Kind{Name: "vintage", Title: "Dark Vintage Amp", Group: "amplifier",
		About: "Warm, murky and soft at the edges, from before rock",
		New:   func() Block { return newAmplifier(&vintageAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 74), percentKnob("tone", "Tone", 0, 45),
			percentKnob("sag", "Sag", 0, 45), levelParameter,
		}})
}

// vintageAmplifier is from the forties: octal tubes with little gain and much room for
// lows, a power amp that bends softly, and a speaker without highs.
var vintageAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 2, low: 25, high: 5000, up: 1.4, down: 2.4},
		{gain: 1.8, low: 40, high: 4500, up: 0.9, down: 2.2, charge: 1.5},
	},
	sag: 0.03, recover: 0.3, low: 160, high: 2600, resonance: 85, voice: [3]float32{-14, 14, 4.5}, middle: 437, trim: -31.0,
	face: [4]speakerBell{{97, 2.1, 14}, {210, 0.8, 14}, {675, 0.4, 14}, {4195, 2.1, 4.5}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.equalizer(50, 50, knobs[1])
		amplifier.presence(0.25 * (knobs[1] - 45))
		gain := taper(knobs[0], -18, 18)
		sagging := knobs[2] * knobs[2] / 1e4
		return amplifierSettings{gain: gain, bright: 0.7 * gain * knobs[1] / 100, corner: 900, drive: 1.4,
			bias: 0.4, sag: 240 * sagging * sagging, depth: 1.2, level: knobs[3] + levelled(knobs[0], 13.2, -2.0)}
	},
}
