package effect

func init() {
	register(&Kind{Name: "tweed", Title: "Tweed Amp", Group: "amplifier",
		About: "Small and raw: it sags and breaks up as you dig in",
		New:   func() Block { return newAmplifier(&tweedAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 64), percentKnob("tone", "Tone", 0, 50),
			percentKnob("sag", "Sag", 0, 55), percentKnob("bias", "Bias", 0, 55), levelParameter,
		}})
}

// tweedAmplifier is a small raw amp without negative feedback: few parts between the
// guitar and a power amp that gives in early.
var tweedAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 1.5, low: 15, high: 9000, up: 1, down: 1.6, cathode: 0.4, below: 60},
		{gain: 4, low: 25, high: 8000, up: 0.8, down: 1.6, cathode: 0.4, below: 60, charge: 6},
	},
	sag: 0.015, recover: 0.22, low: 200, high: 3000, resonance: 105, voice: [3]float32{3.5, -4.5, 3}, middle: 711, trim: -6.0,
	face: [4]speakerBell{{94, 2.3, 9}, {296, 1.9, -5}, {1497, 2.5, 2}, {3580, 0.8, 10.5}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.equalizer(50, 50, knobs[1])
		cold := 1 - knobs[3]/100
		gain := taper(knobs[0], -18, 24)
		return amplifierSettings{gain: gain, bright: gain * knobs[1] / 100, corner: 1000, drive: 1.5,
			bias: 1.45 * cold, gap: 0.5 * cold * cold, sag: 14 * knobs[2] / 100, depth: 1, level: knobs[4] + 7*cold*cold + levelled(knobs[0], 12.8, -3.5)}
	},
}
