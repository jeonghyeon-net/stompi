package effect

func init() {
	register(&Kind{Name: "chime", Title: "Chime Amp", Group: "amplifier",
		About: "Chiming cleans that break up early, with a cut for the top",
		New:   func() Block { return newAmplifier(&chimeAmp) },
		Params: []Param{
			percentKnob("gain", "Gain", 0, 60), percentKnob("bass", "Bass", 0, 35), percentKnob("treble", "Treble", 0, 65),
			percentKnob("cut", "Cut", 0, 30), percentKnob("master", "Master", 0, 60), levelParam,
		}})
}

// chimeAmp is a British class A amp with its top boosted: it rings, and gives in
// softly.
var chimeAmp = ampCircuit{
	tubes: []ampTube{
		{gain: 1.5, low: 60, high: 20000, up: 1.2, down: 1.8, cathode: 0.8, below: 250},
		{gain: 2, low: 40, high: 18000, up: 1.2, down: 1.8, cathode: 0.3, below: 90},
		{gain: 4, low: 40, high: 16000, up: 1.2, down: 1.2},
	},
	stack: &stackParts{1e6, 1e6, 10e3, 100e3, 50e-12, 22e-9, 22e-9}, after: 2,
	sag: 0.012, recover: 0.12, low: 70, high: 13000, resonance: 110, voice: [3]float32{-9, 7, 3}, trim: -17,
	set: func(a *amplifier, p []float32) ampSettings {
		a.eq(p[1], 50, p[2])
		a.presence(8 - 0.2*p[3])
		return ampSettings{gain: taper(p[0], -20, 22), bright: taper(p[0], -18, 16), corner: 1200, drive: taper(p[4], -16, 16),
			bias: 0.25, sag: 1, depth: 0.9, level: p[5] + between(p[0], 7, -7) + between(p[4], 5, -5)}
	},
}
