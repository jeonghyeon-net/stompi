package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "small", Title: "Small Combo Amp", Group: "amplifier",
		About: "Five watts turned up: boxy, squashed and full of growl",
		New:   func() Block { return newAmplifier(&smallAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 82), percentKnob("tone", "Tone", 0, 50),
			percentKnob("power", "Power tube", 0, 75), levelParameter,
		}})
}

// smallAmplifier has a single power tube, which bends one side of a wave long before the
// other, and a transformer and a speaker too small for lows.
var smallAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 1.5, low: 60, high: 9000, up: 1, down: 1.8, cathode: 0.4, below: 100},
		{gain: 2.5, low: 90, high: 7000, up: 0.8, down: 1.8, cathode: 0.4, below: 120, charge: 2},
	},
	sag: 0.01, recover: 0.25, low: 50, high: 2950, resonance: 180, voice: [3]float32{-7.5, 9, 1.5}, middle: 910, trim: -8.6,
	face: [4]amplifierBell{{94, 1.5, 10}, {830, 0.9, 2}, {2600, 0.6, 6}, {9000, 1.2, -6.5}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.Bell, 850, 0.8, 8)
		amplifier.equalizer(50, 50, 1.6*knobs[1]-30)
		gain := taper(knobs[0], -18, 24)
		return amplifierSettings{gain: gain, bright: gain * knobs[1] / 100, corner: 1200, drive: taper(knobs[2], -14, 16),
			bias: 0.9, sag: 0.56, depth: 1.2, level: knobs[3] + levelled(knobs[0], 19.0, -3.7) + levelled(knobs[2], 15.9, -5.8)}
	},
}
