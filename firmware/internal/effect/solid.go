package effect

func init() {
	register(&Kind{Name: "solid", Title: "Solid-State Amp", Group: "amplifier",
		About: "Fast, dry cleans and a distortion of its own",
		New:   func() Block { return newAmplifier(&solidAmp) },
		Params: []Param{
			percentKnob("gain", "Gain", 0, 30), brightSwitch(0),
			percentKnob("bass", "Bass", 0, 60), percentKnob("middle", "Middle", 0, 60), percentKnob("treble", "Treble", 0, 45),
			percentKnob("distortion", "Distortion", 0, 0), levelParam,
		}})
}

// solidAmp has transistors, for jazz: warm, flat and clean at any level, until
// its distortion buzzes.
var solidAmp = ampCircuit{
	tubes: []ampTube{
		{gain: 1, low: 10, high: 20000, up: 1, down: 1},
		{gain: 3, low: 15, high: 20000, up: 2, down: 2},
	},
	stack: &stackParts{250e3, 250e3, 25e3, 56e3, 330e-12, 100e-9, 47e-9}, after: 1,
	sag: 0.01, recover: 0.1, low: 25, high: 16000, resonance: 75, voice: [3]float32{2, -2, -4}, trim: 8,
	set: func(a *amplifier, p []float32) ampSettings {
		a.eq(p[2], p[3], p[4])
		gain := taper(p[5], -6, 34)
		return ampSettings{gain: gain, bright: 1.5 * p[1] * gain, corner: 2500, drive: taper(p[0], -20, 12), depth: 0.3,
			level: p[6] + between(p[5], 3, -24) + between(p[0], 10, -5)}
	},
}
