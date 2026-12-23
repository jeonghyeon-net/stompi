package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "garage", Title: "Garage Amp", Group: "amplifier",
		About: "Honking, ragged grit from a cheap old combo",
		New:   func() Block { return newAmplifier(&garageAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 84), percentKnob("tone", "Tone", 0, 55),
			percentKnob("honk", "Honk", 0, 55), levelParameter,
		}})
}

// garageAmplifier is a catalogue amp: tubes that choke, power tubes that do not match,
// and a cheap speaker that honks.
var garageAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 3, low: 80, high: 4000, up: 1, down: 1.2, cathode: 0.2, below: 150},
		{gain: 5, low: 110, high: 3000, up: 0.6, down: 1.6, cathode: 0.2, below: 150, charge: 8},
	},
	sag: 0.02, recover: 0.3, low: 50, high: 2600, resonance: 140, voice: [3]float32{-7.5, 10, -8.5}, middle: 1630, trim: -7.9,
	face: [4]amplifierBell{{92, 1.5, 10}, {510, 0.7, -8}, {1600, 1.5, 10}, {3800, 1.5, 5.5}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.equalizer(50, 50, knobs[1])
		amplifier.front[0].aim(signal.Bell, 1000, 0.8, 0.22*knobs[2])
		amplifier.presence(0.25 * (knobs[1] - 55))
		gain := taper(knobs[0], -24, 23.5)
		return amplifierSettings{gain: gain, corner: 1000, drive: 1.6,
			bias: 0.7, gap: 0.05 * min(gain*gain/33, 1), sag: 0.6, depth: 1, level: knobs[3] + 0.030*(knobs[2]-55) + levelled(knobs[0], 12.1, -2.3)}
	},
}
