package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "pentode", Title: "Pentode Amp", Group: "amplifier",
		About: "Thick, grainy class A, from full to jangling",
		New:   func() Block { return newAmplifier(&pentodeAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 50),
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
	sag: 0.012, recover: 0.15, low: 65, high: 9100, resonance: 100, voice: [3]float32{-1.6, -4.9, 12.5}, middle: 890, trim: -14.6,
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.HighPass, knobs[1], 0.5, 0)
		amplifier.equalizer(50, 50, 50)
		amplifier.presence(8 - 0.25*knobs[2])
		return amplifierSettings{gain: taper(knobs[0], -18, 24), corner: 1000, drive: taper(knobs[3], -16, 16),
			bias: 0.35, sag: 1.2, depth: 1, level: knobs[4] + levelled(knobs[0], 10.9, -3.2) + levelled(knobs[3], 9.5, -3.9)}
	},
}
