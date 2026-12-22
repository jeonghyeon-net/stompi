package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "bold", Title: "Bold Clean Amp", Group: "amplifier",
		About: "Loud, stiff and proud: every string stays clear",
		New:   func() Block { return newAmplifier(&boldAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Bright volume", 0, 38), percentKnob("normal", "Normal volume", 0, 38),
			percentKnob("bass", "Bass", 0, 45), percentKnob("middle", "Middle", 0, 60), percentKnob("treble", "Treble", 0, 50),
			percentKnob("presence", "Presence", 0, 40), percentKnob("master", "Master", 0, 45), levelParameter,
		}})
}

// boldAmplifier is a British amp built like a tank: its supply never sags, its power
// tubes hardly bend, and its tone stack keeps middles that others scoop.
var boldAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 1, low: 30, high: 20000, up: 1.6, down: 2.2, cathode: 0.5, below: 120},
		{gain: 3, low: 30, high: 20000, up: 1.6, down: 2, cathode: 0.5, below: 90},
		{gain: 2, low: 30, high: 20000, up: 2, down: 2},
	},
	stack: &stackParts{250e3, 500e3, 100e3, 100e3, 220e-12, 47e-9, 22e-9}, after: 1,
	sag: 0.005, recover: 0.05, low: 20, high: 4400, resonance: 95, voice: [3]float32{-12, -13.3, -18}, middle: 410, trim: 0.3,
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.LowShelf, 200, 0.7071, 0.05*(knobs[2]-45))
		amplifier.equalizer(knobs[2], knobs[3], knobs[4])
		amplifier.presence(0.14 * knobs[5])
		return amplifierSettings{gain: taper(knobs[1], -24, 26), bright: taper(knobs[0], -24, 28), corner: 700, drive: taper(knobs[6], -14, 18),
			depth: 0.4, level: knobs[7] + levelled(max(knobs[0], knobs[1]), 21, -12.8) + levelled(knobs[6], 10.8, -11.5)}
	},
}
