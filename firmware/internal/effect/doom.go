package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "doom", Title: "Doom Amp", Group: "amplifier",
		About: "Crushing, slow lows with a wall of fur on top",
		New:   func() Block { return newAmplifier(&doomAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Bright volume", 0, 58), percentKnob("normal", "Normal volume", 0, 66),
			percentKnob("bass", "Bass", 0, 65), percentKnob("middle", "Middle", 0, 50), percentKnob("treble", "Treble", 0, 45),
			percentKnob("master", "Master", 0, 70), levelParameter,
		}})
}

// doomAmplifier is 150 W with both its volumes up: the full channel floods the tubes
// with lows until they choke on them.
var doomAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 2, low: 10, high: 9000, up: 1, down: 1.5, cathode: 0.2, below: 40},
		{gain: 3, low: 15, high: 6000, up: 0.8, down: 1.3, cathode: 0.1, below: 40, charge: 2},
		{gain: 4, low: 20, high: 9000, up: 1, down: 1},
	},
	stack: &stackParts{250e3, 1e6, 25e3, 56e3, 250e-12, 47e-9, 22e-9}, after: 2,
	sag: 0.02, recover: 0.2, low: 50, high: 2600, resonance: 65, voice: [3]float32{-10.5, -9, -3}, middle: 770, trim: -17.2,
	face: [4]amplifierBell{{94, 1.5, 3}, {260, 1.1, 4}, {1700, 1.4, 7.5}, {3400, 1.4, 7}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.LowShelf, 150, 0.7071, 12)
		amplifier.equalizer(knobs[2], knobs[3], knobs[4])
		return amplifierSettings{gain: taper(knobs[1], -26, 18), bright: taper(knobs[0], -14, 28), corner: 700, drive: amplifier.master(knobs[5], -16, 18),
			sag: 0.6, depth: 1.8, level: knobs[6] + 0.025*(knobs[3]-50) + levelled(max(knobs[0], knobs[1]), 12.2, -0.8) + levelled(knobs[5], 16.2, -3.0)}
	},
}
