package effect

func init() {
	register(&Kind{Name: "lead", Title: "Lead Amp", Group: "amplifier",
		About: "Singing gain that cascades through the tubes",
		New:   func() Block { return newAmplifier(&leadAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 76), brightSwitch(0),
			percentKnob("bass", "Bass", 0, 35), percentKnob("middle", "Middle", 0, 75), percentKnob("treble", "Treble", 0, 60),
			percentKnob("presence", "Presence", 0, 35), percentKnob("master", "Master", 0, 50), levelParameter,
		}})
}

// leadAmplifier sings: its tone stack comes before two more tubes that clip, so
// that the middles sustain and the highs stay round.
var leadAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 1.5, low: 30, high: 14000, up: 1.2, down: 1.8, cathode: 0.5, below: 100},
		{gain: 18, low: 90, high: 7000, up: 1, down: 1.5, cathode: 0.6, below: 200, charge: 1},
		{gain: 6, low: 90, high: 7000, up: 1, down: 1.5, cathode: 0.5, below: 200, charge: 1},
		{gain: 1, low: 40, high: 10000, up: 1, down: 1},
	},
	stack: &stackParts{250e3, 250e3, 25e3, 100e3, 250e-12, 100e-9, 47e-9}, after: 1,
	sag: 0.01, recover: 0.12, low: 70, high: 5450, resonance: 95, voice: [3]float32{6, 8.5, 2.5}, middle: 547, trim: -26.7,
	face: [4]speakerBell{{65, 2.1, -12.5}, {595, 0.9, 4.5}, {1188, 2.1, 7}, {9000, 2.1, -6.5}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.equalizer(knobs[2], knobs[3], knobs[4])
		amplifier.presence(0.3*(knobs[5]-35) + 6*knobs[1])
		return amplifierSettings{gain: taper(knobs[0], -16, 24), bright: knobs[1] * taper(knobs[0], -4, 32), corner: 1500, drive: amplifier.master(knobs[6], -18, 16),
			sag: 0.5, depth: 0.8, level: knobs[7] + levelled(knobs[0], 7.2, 0.2) + levelled(knobs[6], 13.7, -2.7)}
	},
}
