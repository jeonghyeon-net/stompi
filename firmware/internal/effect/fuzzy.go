package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "fuzzy", Title: "Fuzzy Crunch Amp", Group: "amplifier",
		About: "Thick and furry, with a cut for the lows",
		New:   func() Block { return newAmplifier(&fuzzyAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 76),
			{Name: "low", Title: "Low cut", Unit: "Hz", Min: 20, Max: 700, Default: 50, Log: true},
			percentKnob("bass", "Bass", 0, 55), percentKnob("treble", "Treble", 0, 50),
			percentKnob("drive", "Power drive", 0, 65), levelParameter,
		}})
}

// fuzzyAmplifier is a British amp with a tone control of two knobs, which leaves the
// middles alone, between tubes that choke: all lows go into them.
var fuzzyAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 2, low: 15, high: 10000, up: 1, down: 1.4, cathode: 0.2, below: 60},
		{gain: 5, low: 20, high: 6000, up: 0.6, down: 1.5, cathode: 0.1, below: 60, charge: 6},
		{gain: 2, low: 30, high: 8000, up: 1, down: 1},
	},
	sag: 0.012, recover: 0.15, low: 50, high: 2600, resonance: 95, voice: [3]float32{-10, -4, -0.5}, middle: 910, trim: -14.7,
	face: [4]amplifierBell{{260, 0.8, 5}, {320, 0.9, 5.5}, {2000, 0.9, 6.5}, {3700, 1.5, 7.5}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.HighPass, knobs[1], 0.5, 0)
		amplifier.front[1].aim(signal.LowShelf, 150, 0.7071, 0.08*(knobs[2]-50))
		amplifier.equalizer(knobs[2], 50, knobs[3])
		amplifier.presence(0.2 * (knobs[3] - 50))
		return amplifierSettings{gain: taper(knobs[0], -26, 21), corner: 1000, drive: amplifier.master(knobs[4], -14, 18),
			bias: 0.2, sag: 0.38, depth: 1, level: knobs[5] + 0.024*(knobs[3]-50) + levelled(knobs[0], 14.1, -1.6) + levelled(knobs[4], 12.6, -2.2)}
	},
}
