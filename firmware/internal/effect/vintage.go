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
		{gain: 3.5, low: 40, high: 4500, up: 0.7, down: 2.2, charge: 2},
	},
	sag: 0.03, recover: 0.3, low: 50, high: 2600, resonance: 85, voice: [3]float32{-6, 10, -6}, middle: 440, trim: -10.0,
	face: [4]amplifierBell{{150, 0.8, 8.5}, {230, 0.5, 8.5}, {600, 1.5, 5}, {3700, 1.5, 4}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.equalizer(50, 50, knobs[1])
		amplifier.presence(0.25 * (knobs[1] - 45))
		gain := taper(knobs[0], -18, 18)
		return amplifierSettings{gain: gain, bright: 0.7 * gain * knobs[1] / 100, corner: 900, drive: 1.4,
			bias: 0.4, sag: sagging(knobs[2]), depth: 1.2, level: knobs[3] + 0.03*(knobs[2]-45) + levelled(knobs[0], 12.6, -4.5)}
	},
}
