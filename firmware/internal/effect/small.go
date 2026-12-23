package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "small", Title: "Small Combo Amp", Group: "amplifier",
		About: "Five watts turned up: boxy, squashed and full of growl",
		New:   func() Block { return newAmplifier(&smallAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 72), percentKnob("tone", "Tone", 0, 50),
			percentKnob("power", "Power tube", 0, 65), levelParameter,
		}})
}

// smallAmplifier has a single power tube, which bends one side of a wave long before the
// other, and a transformer and a speaker too small for lows.
var smallAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 1.5, low: 60, high: 9000, up: 1, down: 1.8, cathode: 0.4, below: 100},
		{gain: 2.5, low: 90, high: 7000, up: 0.8, down: 1.8, cathode: 0.4, below: 120, charge: 2},
	},
	sag: 0.01, recover: 0.25, low: 160, high: 3350, resonance: 180, voice: [3]float32{-14, 8.5, 14}, middle: 1083, trim: -23.1,
	face: [4]speakerBell{{95, 2.1, 14}, {180, 0.6, 7.5}, {685, 0.4, 9}, {8896, 1.3, -13.5}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.Bell, 850, 0.8, 8)
		amplifier.equalizer(50, 50, 1.6*knobs[1]-30)
		gain := taper(knobs[0], -18, 24)
		return amplifierSettings{gain: gain, bright: gain * knobs[1] / 100, corner: 1200, drive: taper(knobs[2], -14, 16),
			bias: 0.9, sag: 1.2, depth: 1.2, level: knobs[3] + levelled(knobs[0], 17.5, -3.8) + levelled(knobs[2], 13.0, -3.7)}
	},
}
