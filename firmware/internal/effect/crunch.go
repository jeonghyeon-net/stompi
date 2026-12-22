package effect

func init() {
	register(&Kind{Name: "crunch", Title: "Crunch Amp", Group: "amplifier",
		About: "Two volumes to mix, from rock crunch to a roar",
		New:   func() Block { return newAmplifier(&crunchAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Bright volume", 0, 50), percentKnob("normal", "Normal volume", 0, 35),
			percentKnob("bass", "Bass", 0, 45), percentKnob("middle", "Middle", 0, 70), percentKnob("treble", "Treble", 0, 60),
			percentKnob("presence", "Presence", 0, 45), percentKnob("master", "Master", 0, 65), levelParameter,
		}})
}

// crunchAmplifier is a British stack with its two channels jumped, one bright and one
// full, each with its volume: middles that bark.
var crunchAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 1.5, low: 40, high: 16000, up: 1, down: 1.5, cathode: 1, below: 180},
		{gain: 5, low: 50, high: 12000, up: 1, down: 1.4, cathode: 0.4, below: 120, charge: 2},
		{gain: 5, low: 40, high: 14000, up: 1, down: 1},
	},
	stack: &stackParts{250e3, 1e6, 25e3, 33e3, 470e-12, 22e-9, 22e-9}, after: 2,
	sag: 0.01, recover: 0.08, low: 45, high: 2800, resonance: 100, voice: [3]float32{-6.3, -9.4, -1.9}, middle: 460, trim: -11.6,
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.equalizer(knobs[2], knobs[3], knobs[4])
		amplifier.presence(0.14 * knobs[5])
		return amplifierSettings{gain: taper(knobs[1], -24, 26), bright: taper(knobs[0], -26, 26), corner: 500, drive: taper(knobs[6], -16, 14),
			bias: 0.2, sag: 0.6, depth: 0.8, level: knobs[7] + levelled(max(knobs[0], knobs[1]), 11.3, -2.5) + levelled(knobs[6], 8, -5.3)}
	},
}
