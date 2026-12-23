package effect

func init() {
	register(&Kind{Name: "tweed", Title: "Tweed Amp", Group: "amplifier",
		About: "Small and raw: it sags and breaks up as you dig in",
		New:   func() Block { return newAmplifier(&tweedAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 64), percentKnob("tone", "Tone", 0, 50),
			percentKnob("sag", "Sag", 0, 45), percentKnob("bias", "Bias", 0, 55), levelParameter,
		}})
}

// tweedAmplifier is a small raw amp without negative feedback: few parts between the
// guitar and a power amp that gives in early.
var tweedAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 1.5, low: 15, high: 9000, up: 1, down: 1.6, cathode: 0.4, below: 60},
		{gain: 4, low: 25, high: 8000, up: 0.8, down: 1.6, cathode: 0.4, below: 60, charge: 6},
	},
	sag: 0.015, recover: 0.22, low: 160, high: 2600, resonance: 105, voice: [3]float32{2.5, -5, 0}, middle: 834, trim: -10.9,
	face: [4]speakerBell{{96, 2.1, 10}, {311, 1.8, -3}, {2600, 0.6, 6.5}, {3850, 1.2, 9.5}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.equalizer(50, 50, knobs[1])
		cold := 1 - knobs[3]/100
		gain := taper(knobs[0], -18, 24)
		return amplifierSettings{gain: gain, bright: gain * knobs[1] / 100, corner: 1000, drive: 1.5,
			bias: 1.45 * cold, gap: 1.2 * cold * cold, sag: 60 * knobs[2] * knobs[2] / 1e4, depth: 1, level: knobs[4] + 7*cold*cold + levelled(knobs[0], 27.3, -0.5)}
	},
}
