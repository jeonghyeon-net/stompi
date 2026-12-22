package effect

func init() {
	register(&Kind{Name: "vintage", Title: "Dark Vintage Amp", Group: "amplifier",
		About: "Warm, murky and soft at the edges, from before rock",
		New:   func() Block { return newAmplifier(&vintageAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 58), percentKnob("tone", "Tone", 0, 45),
			percentKnob("sag", "Sag", 0, 55), levelParameter,
		}})
}

// vintageAmplifier is from the forties: octal tubes with little gain and much room for
// lows, a power amp that bends softly, and a speaker without highs.
var vintageAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 2, low: 25, high: 5000, up: 1.4, down: 2.4},
		{gain: 1.8, low: 40, high: 4500, up: 0.9, down: 2.2, charge: 1.5},
	},
	sag: 0.009, recover: 0.35, low: 45, high: 5600, resonance: 85, voice: [3]float32{-9, 13.7, -6.5}, middle: 280, trim: -17,
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.equalizer(50, 50, knobs[1])
		amplifier.presence(0.08 * (knobs[1] - 50))
		gain := taper(knobs[0], -12, 12)
		return amplifierSettings{gain: gain, bright: 0.7 * gain * knobs[1] / 100, corner: 900, drive: 1.4,
			bias: 0.5, sag: 5 * knobs[2] / 100, depth: 1.2, level: knobs[3] + levelled(knobs[0], 5.7, -1.6)}
	},
}
