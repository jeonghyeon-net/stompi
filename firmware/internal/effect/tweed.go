package effect

func init() {
	register(&Kind{Name: "tweed", Title: "Tweed Amp", Group: "amplifier",
		About: "Small and raw: it sags and breaks up as you dig in",
		New:   func() Block { return newAmplifier(&tweedAmp) },
		Params: []Param{
			percentKnob("gain", "Gain", 0, 55), percentKnob("tone", "Tone", 0, 50),
			percentKnob("sag", "Sag", 0, 50), percentKnob("bias", "Bias", 0, 65), levelParam,
		}})
}

// tweedAmp is a small raw amp without negative feedback: few parts between the
// guitar and a power amp that gives in early.
var tweedAmp = ampCircuit{
	tubes: []ampTube{
		{gain: 1.5, low: 15, high: 9000, up: 1, down: 1.6, cathode: 0.4, below: 60},
		{gain: 2.5, low: 25, high: 8000, up: 0.8, down: 1.6, cathode: 0.4, below: 60, charge: 6},
	},
	sag: 0.015, recover: 0.25, low: 55, high: 7000, resonance: 105, voice: [3]float32{-8, 4, 2}, trim: -12,
	set: func(a *amplifier, p []float32) ampSettings {
		a.eq(50, 50, p[1])
		gain := taper(p[0], -18, 24)
		return ampSettings{gain: gain, bright: gain * p[1] / 100, corner: 1000, drive: 1.5,
			bias: 1.6 * (1 - p[3]/100), sag: 5 * p[2] / 100, depth: 1, level: p[4] + between(p[0], 8, -7)}
	},
}
