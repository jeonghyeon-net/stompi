package effect

func init() {
	register(&Kind{Name: "solid", Title: "Solid-State Amp", Group: "amplifier",
		About: "Fast, dry cleans and a distortion of its own",
		New:   func() Block { return newAmplifier(&solidAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 30), brightSwitch(0),
			percentKnob("bass", "Bass", 0, 60), percentKnob("middle", "Middle", 0, 60), percentKnob("treble", "Treble", 0, 45),
			percentKnob("distortion", "Distortion", 0, 0), levelParameter,
		}})
}

// solidAmplifier has transistors, for quick playing: full lows, hollow middles and clean at
// any level, until its distortion buzzes.
var solidAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 1, low: 10, high: 20000, up: 1, down: 1},
		{gain: 3, low: 15, high: 20000, up: 2, down: 2},
	},
	stack: &stackParts{250e3, 250e3, 25e3, 56e3, 330e-12, 100e-9, 47e-9}, after: 1,
	sag: 0.01, recover: 0.1, low: 120, high: 20000, resonance: 75, voice: [3]float32{2.2, -5.5, 0.8}, middle: 1800, trim: -6.2,
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.equalizer(knobs[2], knobs[3], knobs[4])
		gain := taper(knobs[5], -6, 34)
		return amplifierSettings{gain: gain, bright: 2.2 * knobs[1] * gain, corner: 2500, drive: taper(knobs[0], -20, 12), depth: 0.3,
			level: knobs[6] + levelled(knobs[5], 18.3, -10.3) + levelled(knobs[0], 10, -13.6)}
	},
}
