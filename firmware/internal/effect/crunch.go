package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "crunch", Title: "Crunch Amp", Group: "amplifier",
		About: "Two volumes to mix, from rock crunch to a roar",
		New:   func() Block { return newAmplifier(&crunchAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Bright volume", 0, 60), percentKnob("normal", "Normal volume", 0, 45),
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
	sag: 0.01, recover: 0.08, low: 160, high: 3650, resonance: 100, voice: [3]float32{-14, -5, -4.5}, middle: 614, trim: -14.2,
	face: [4]speakerBell{{100, 2.1, 11}, {439, 1.9, -8.5}, {2600, 0.4, 3.5}, {8881, 1.4, -11.5}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.Bell, 1000, 0.7071, 5)
		amplifier.equalizer(knobs[2], knobs[3], knobs[4])
		amplifier.presence(0.3 * (knobs[5] - 50))
		return amplifierSettings{gain: taper(knobs[1], -24, 26), bright: taper(knobs[0], -26, 26), corner: 500, drive: amplifier.master(knobs[6], -16, 18),
			bias: 0.2, sag: 0.6, depth: 0.8, level: knobs[7] + levelled(max(knobs[0], knobs[1]), 10.1, 0.4) + levelled(knobs[6], 10.6, -0.7)}
	},
}
