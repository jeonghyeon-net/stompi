package effect

func init() {
	register(&Kind{Name: "clean", Title: "Clean Amp", Group: "amplifier",
		About: "Wide, glassy cleans with a bright switch",
		New:   func() Block { return newAmplifier(&cleanAmp) },
		Params: []Param{
			percentKnob("gain", "Gain", 0, 40), brightSwitch(1),
			percentKnob("bass", "Bass", 0, 45), percentKnob("middle", "Middle", 0, 50), percentKnob("treble", "Treble", 0, 55),
			percentKnob("presence", "Presence", 0, 40), levelParam,
		}})
}

// cleanAmp is a glassy American amp: much headroom, and a tone stack that
// scoops the mids.
var cleanAmp = ampCircuit{
	tubes: []ampTube{
		{gain: 1, low: 20, high: 20000, up: 1.5, down: 2.5, cathode: 0.3, below: 90},
		{gain: 5, low: 25, high: 16000, up: 1.5, down: 2.5, cathode: 0.3, below: 90},
		{gain: 1, low: 30, high: 16000, up: 1.5, down: 1.5},
	},
	stack: &stackParts{250e3, 250e3, 10e3, 100e3, 250e-12, 100e-9, 47e-9}, after: 1,
	sag: 0.01, recover: 0.1, low: 40, high: 12000, resonance: 90, voice: [3]float32{8, -6, 0}, trim: -11.5,
	set: func(a *amplifier, p []float32) ampSettings {
		a.eq(p[2], p[3], p[4])
		a.presence(0.14 * p[5])
		return ampSettings{gain: taper(p[0], -14, 32), bright: p[1] * taper(p[0], -6, 22), corner: 1200,
			drive: 1, sag: 0.4, depth: 0.7, level: p[6] + between(p[0], 5, -13)}
	},
}
