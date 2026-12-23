package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "bold", Title: "Bold Clean Amp", Group: "amplifier",
		About: "Loud, stiff and proud: every string stays clear",
		New:   func() Block { return newAmplifier(&boldAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Bright volume", 0, 36), percentKnob("normal", "Normal volume", 0, 38),
			percentKnob("bass", "Bass", 0, 45), percentKnob("middle", "Middle", 0, 60), percentKnob("treble", "Treble", 0, 50),
			percentKnob("presence", "Presence", 0, 40), percentKnob("master", "Master", 0, 45), levelParameter,
		}})
}

// boldAmplifier is a British amp built like a tank: its supply never sags, its power
// tubes hardly bend, and its tone stack keeps middles that others scoop.
var boldAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 1, low: 30, high: 20000, up: 1.6, down: 2.2, cathode: 0.5, below: 120},
		{gain: 3, low: 30, high: 20000, up: 1.1, down: 2.8, cathode: 0.5, below: 90},
		{gain: 2, low: 30, high: 20000, up: 2.4, down: 1.6},
	},
	stack: &stackParts{250e3, 500e3, 100e3, 100e3, 220e-12, 47e-9, 22e-9}, after: 1,
	sag: 0.005, recover: 0.05, low: 200, high: 4350, resonance: 95, voice: [3]float32{-7.5, -6, -0.5}, middle: 448, trim: -9.1,
	face: [4]speakerBell{{95, 2.5, 1.5}, {638, 2.5, 3}, {1240, 1.1, 7}, {2276, 2.5, 3}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.LowShelf, 200, 0.7071, 0.05*(knobs[2]-45))
		amplifier.equalizer(knobs[2], knobs[3], knobs[4])
		amplifier.presence(0.3 * (knobs[5] - 50))
		return amplifierSettings{gain: taper(knobs[1], -24, 26), bright: taper(knobs[0], -24, 28), corner: 700, drive: amplifier.master(knobs[6], -14, 22),
			sag: -0.3, depth: 0.4, level: knobs[7] + levelled(max(knobs[0], knobs[1]), 20.9, -12.6) + levelled(knobs[6], 11.4, -11.2)}
	},
}
