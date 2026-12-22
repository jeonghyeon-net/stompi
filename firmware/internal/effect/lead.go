package effect

func init() {
	register(&Kind{Name: "lead", Title: "Lead Amp", Group: "amplifier",
		About: "Singing gain that cascades through the tubes",
		New:   func() Block { return newAmplifier(&leadAmp) },
		Params: []Param{
			percentKnob("gain", "Gain", 0, 60), brightSwitch(0),
			percentKnob("bass", "Bass", 0, 35), percentKnob("middle", "Middle", 0, 75), percentKnob("treble", "Treble", 0, 60),
			percentKnob("presence", "Presence", 0, 35), percentKnob("master", "Master", 0, 50), levelParam,
		}})
}

// leadAmp sings: its tone stack comes before two more tubes that clip, so
// that the mids sustain and the highs stay round.
var leadAmp = ampCircuit{
	tubes: []ampTube{
		{gain: 1.5, low: 30, high: 14000, up: 1.2, down: 1.8, cathode: 0.5, below: 100},
		{gain: 10, low: 90, high: 5000, up: 1, down: 1.5, cathode: 0.6, below: 200, charge: 1},
		{gain: 6, low: 90, high: 5000, up: 1, down: 1.5, cathode: 0.5, below: 200, charge: 1},
		{gain: 1, low: 40, high: 10000, up: 1, down: 1},
	},
	stack: &stackParts{250e3, 250e3, 25e3, 100e3, 250e-12, 100e-9, 47e-9}, after: 1,
	sag: 0.01, recover: 0.12, low: 60, high: 6500, resonance: 95, voice: [3]float32{0, 6, -9}, trim: -18,
	set: func(a *amplifier, p []float32) ampSettings {
		a.eq(p[2], p[3], p[4])
		a.presence(0.14 * p[5])
		return ampSettings{gain: taper(p[0], -16, 24), bright: p[1] * taper(p[0], -4, 32), corner: 1500, drive: taper(p[6], -18, 14),
			sag: 0.5, depth: 0.8, level: p[7] + between(p[0], 5, -5) + between(p[6], 3, -5)}
	},
}
