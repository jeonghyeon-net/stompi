package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "modern", Title: "Modern Amp", Group: "amplifier",
		About: "Tight and heavy, with depth and presence",
		New:   func() Block { return newAmplifier(&modernAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 50),
			{Name: "tight", Title: "Tight", Unit: "Hz", Min: 30, Max: 1000, Default: 160, Log: true, OffLeast: true},
			percentKnob("bass", "Bass", 0, 55), percentKnob("middle", "Middle", 0, 25), percentKnob("treble", "Treble", 0, 65),
			percentKnob("presence", "Presence", 0, 55), percentKnob("depth", "Depth", 0, 60),
			percentKnob("master", "Master", 0, 35), levelParameter,
		}})
}

// modernAmplifier is for metal: the lows go before four tubes in a row and come back
// after them, from the tone stack and the depth of the power amp.
var modernAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 2.4, low: 60, high: 16000, up: 1, down: 1.5, cathode: 0.6, below: 200},
		{gain: 6, low: 100, high: 9000, up: 1, down: 1.2, cathode: 0.6, below: 250},
		{gain: 5, low: 100, high: 8000, up: 1, down: 1.4, cathode: 0.4, below: 200},
		{gain: 4, low: 30, high: 14000, up: 1.2, down: 1.2},
	},
	stack: &stackParts{250e3, 1e6, 25e3, 47e3, 500e-12, 20e-9, 20e-9}, after: 3,
	sag: 0.005, recover: 0.05, low: 44, high: 3450, resonance: 85, voice: [3]float32{2.5, -5.5, -4}, middle: 320, trim: -17.9,
	face: [4]amplifierBell{{85, 1.5, 5.5}, {660, 1.1, 5}, {1100, 1.5, 5.5}, {4100, 1.5, 9.5}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.HighPass, knobs[1], 0.7071, 0)
		amplifier.front[1].aim(signal.HighShelf, 1200, 0.7071, 9)
		amplifier.front[2].aim(signal.LowPass, 3500, 0.7071, 0)
		amplifier.equalizer(knobs[2], knobs[3], knobs[4])
		amplifier.presence(0.3 * (knobs[5] - 50))
		gain := taper(knobs[0], -18, 30)
		thin := min(1, 220/knobs[1]) // what comes through is the quieter, the tighter it is
		return amplifierSettings{gain: gain, bright: 0.3 * gain, corner: 1000, drive: amplifier.master(knobs[7], -16, 18),
			gap: 2e-5 * knobs[0] * knobs[0] * thin * thin, sag: 0.4, depth: 6 * knobs[6] * knobs[6] / 1e4, level: knobs[8] + 0.024*(knobs[4]-65) - 4*knobs[6]*knobs[6]/1e4 + levelled(knobs[0], 3.5, 0.6) + levelled(knobs[7], 10.8, -4.9)}
	},
}
