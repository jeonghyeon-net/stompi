package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "pentode", Title: "Pentode Amp", Group: "amplifier",
		About: "Thick, grainy class A, from full to jangling",
		New:   func() Block { return newAmplifier(&pentodeAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 66),
			{Name: "low", Title: "Low cut", Unit: "Hz", Min: 20, Max: 700, Default: 40, Log: true},
			percentKnob("cut", "High cut", 0, 40), percentKnob("master", "Master", 0, 65), levelParameter,
		}})
}

// pentodeAmplifier has one pentode in front of class A power tubes and nothing else: it
// has the gain of two tubes, bends both sides harder, and keeps all the middles.
var pentodeAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 3, low: 15, high: 9000, up: 0.7, down: 0.9, cathode: 0.1, below: 40, charge: 2},
		{gain: 2, low: 20, high: 12000, up: 1.2, down: 1.2},
	},
	sag: 0.012, recover: 0.15, low: 50, high: 6450, resonance: 100, voice: [3]float32{-9.5, -10, 10}, middle: 600, trim: -8.1,
	face: [4]amplifierBell{{60, 1.5, -3.5}, {180, 1.2, -2.5}, {880, 1.5, -9.5}, {4000, 1.0, 9.5}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.HighPass, knobs[1], 0.5, 0)
		amplifier.equalizer(50, 50, 50)
		amplifier.presence(8 - 0.3*knobs[2])
		return amplifierSettings{gain: taper(knobs[0], -18, 24), corner: 1000, drive: amplifier.master(knobs[3], -16, 18),
			bias: 0.35, sag: 0.56, depth: 1, level: knobs[4] + levelled(knobs[0], 14.2, -5.1) + levelled(knobs[3], 15.7, -7.2)}
	},
}
