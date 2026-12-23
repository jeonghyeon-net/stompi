package effect

func init() {
	register(&Kind{Name: "doom", Title: "Doom Amp", Group: "amplifier",
		About: "Crushing, slow lows with a wall of fur on top",
		New:   func() Block { return newAmplifier(&doomAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Bright volume", 0, 58), percentKnob("normal", "Normal volume", 0, 78),
			percentKnob("bass", "Bass", 0, 65), percentKnob("middle", "Middle", 0, 50), percentKnob("treble", "Treble", 0, 45),
			percentKnob("master", "Master", 0, 70), levelParameter,
		}})
}

// doomAmplifier is 150 W with both its volumes up: the full channel floods the tubes
// with lows until they choke on them.
var doomAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 2, low: 10, high: 9000, up: 1, down: 1.5, cathode: 0.2, below: 40},
		{gain: 7, low: 15, high: 6000, up: 0.8, down: 1.3, cathode: 0.1, below: 40, charge: 5},
		{gain: 4, low: 20, high: 9000, up: 1, down: 1},
	},
	stack: &stackParts{250e3, 1e6, 25e3, 56e3, 250e-12, 47e-9, 22e-9}, after: 2,
	sag: 0.02, recover: 0.2, low: 128, high: 1950, resonance: 65, voice: [3]float32{2.5, -11.5, -2}, middle: 844, trim: -20.2,
	face: [4]speakerBell{{81, 2.5, 5}, {316, 0.5, 6}, {1649, 1.0, 9.5}, {3592, 0.8, 15}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.equalizer(knobs[2], knobs[3], knobs[4])
		return amplifierSettings{gain: taper(knobs[1], -26, 26), bright: taper(knobs[0], -22, 30), corner: 700, drive: amplifier.master(knobs[5], -16, 18),
			sag: 4, depth: 1.8, level: knobs[6] + levelled(max(knobs[0], knobs[1]), 7.9, -0.2) + levelled(knobs[5], 6.5, -1.1)}
	},
}
