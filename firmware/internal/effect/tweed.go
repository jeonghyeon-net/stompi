package effect

func init() {
	register(&Kind{Name: "tweed", Title: "Tweed Amp", Group: "amplifier",
		About: "Small and raw: it sags and breaks up as you dig in",
		New:   func() Block { return newAmplifier(&tweedAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 72), percentKnob("tone", "Tone", 0, 50),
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
	sag: 0.06, recover: 0.22, swell: 0.18, low: 50, high: 2800, resonance: 105, voice: [3]float32{-1.5, -6.5, 2.5}, middle: 630, trim: -11.0,
	face: [4]amplifierBell{{100, 1.5, 8.5}, {330, 1.3, -3.5}, {2300, 0.5, 8.5}, {3700, 1.4, 8.5}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.equalizer(50, 50, knobs[1])
		amplifier.loosen(0.055 * (knobs[2] - 45))
		cold := 1 - knobs[3]/100 // which is thin and brittle
		amplifier.presence(14 * (cold - 0.45))
		gain := taper(knobs[0], -15, 24)
		return amplifierSettings{gain: gain, bright: gain * knobs[1] / 100, corner: 1000, drive: 1.5,
			bias: 1.45 * cold, gap: 1.5 * cold * cold * cold * min(gain*gain/16, 1), sag: 0.45 * sagging(knobs[2]), depth: 0.6 + 0.007*knobs[2], level: knobs[4] - 0.045*(knobs[3]-55) - 0.02*(knobs[2]-45) + 15*cold*cold + levelled(knobs[0], 10.1, -5.9)}
	},
}
