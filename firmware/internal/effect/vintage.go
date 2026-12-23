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
	sag: 0.009, recover: 0.3, low: 160, high: 2600, resonance: 85, voice: [3]float32{-14, 14, 7.5}, middle: 445, trim: -30.6,
	face: [4]speakerBell{{97, 2.1, 14}, {208, 0.8, 14}, {605, 0.4, 14}, {9000, 1.4, -9.5}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.equalizer(50, 50, knobs[1])
		amplifier.presence(0.25 * (knobs[1] - 45))
		gain := taper(knobs[0], -18, 18)
		return amplifierSettings{gain: gain, bright: 0.7 * gain * knobs[1] / 100, corner: 900, drive: 1.4,
			bias: 0.4, sag: 70 * knobs[2] * knobs[2] / 1e4, depth: 1.2, level: knobs[3] + levelled(knobs[0], 12.6, -0.8)}
	},
}
