package effect

func init() {
	register(&Kind{Name: "black-panel", Title: "Black-Panel Amp", Group: "amplifier",
		About: "Sweet, hollow cleans that growl from halfway up",
		New:   func() Block { return newAmplifier(&blackPanelAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 64), percentKnob("bass", "Bass", 0, 45), percentKnob("treble", "Treble", 0, 55),
			percentKnob("sag", "Sag", 0, 45), levelParameter,
		}})
}

// blackPanelAmplifier is a small American combo of the sixties: a tone stack without a
// knob for the middles, and a power amp of 20 W that runs out early.
var blackPanelAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 1, low: 20, high: 20000, up: 1.2, down: 2, cathode: 0.3, below: 90},
		{gain: 5, low: 30, high: 12000, up: 1.2, down: 2, cathode: 0.3, below: 90},
		{gain: 2, low: 60, high: 12000, up: 1, down: 1.3, charge: 1},
	},
	stack: &stackParts{250e3, 250e3, 13.6e3, 100e3, 250e-12, 100e-9, 47e-9}, after: 1,
	sag: 0.03, recover: 0.18, low: 160, high: 2600, resonance: 95, voice: [3]float32{-5.5, -7.5, -13.5}, middle: 569, trim: -9.7,
	face: [4]speakerBell{{111, 1.2, 14}, {804, 1.5, -5.5}, {1650, 1.7, 12}, {3997, 1.1, 9.5}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.equalizer(knobs[1], 50, knobs[2])
		sagging := knobs[3] * knobs[3] / 1e4
		return amplifierSettings{gain: taper(knobs[0], -14, 28), corner: 1500, drive: 1.4,
			bias: 0.15, sag: 320 * sagging * sagging, depth: 0.9, level: knobs[4] + levelled(knobs[0], 15.4, -2.1)}
	},
}
