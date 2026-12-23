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
		{gain: 3.5, low: 40, high: 4500, up: 0.7, down: 2.2, charge: 1.5},
	},
	sag: 0.08, recover: 0.2, swell: 0.3, low: 50, high: 2850, resonance: 85, voice: [3]float32{-5, 10, -5.5}, middle: 450, trim: -6.0,
	face: [4]amplifierBell{{150, 0.8, 8}, {240, 0.4, 8.5}, {600, 1.5, 5}, {3800, 1.5, 3}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.equalizer(50, 50, knobs[1])
		amplifier.loosen(0.12 * (knobs[2] - 45))
		amplifier.presence(0.36 * (knobs[1] - 45))
		gain := taper(knobs[0], -18, 18)
		return amplifierSettings{gain: gain, bright: 0.7 * gain * knobs[1] / 100, corner: 900, drive: 0.8,
			bias: 0.4, sag: 1.5 * sagging(knobs[2]), depth: 1.2, level: knobs[3] + 0.015*(knobs[2]-45) + levelled(knobs[0], 14.0, -5.5)}
	},
}
