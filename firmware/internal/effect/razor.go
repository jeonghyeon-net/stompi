package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "razor", Title: "Razor Amp", Group: "amplifier",
		About: "Transistors for metal: a tight, buzzing and hollow",
		New:   func() Block { return newAmplifier(&razorAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 65), percentKnob("bass", "Bass", 0, 55),
			frequencyKnob("contour", "Contour", 250, 2000, 520), percentKnob("scoop", "Scoop", 0, 75),
			percentKnob("treble", "Treble", 0, 55), levelParameter,
		}})
}

// razorAmplifier has no tubes: transistors and diodes clip both sides at once, nothing
// sags, and the scoop can be put anywhere.
var razorAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 3, low: 120, high: 20000, up: 1, down: 1},
		{gain: 7, low: 200, high: 4400, up: 1, down: 1},
		{gain: 4.5, low: 30, high: 6000, up: 1.2, down: 1.2},
	},
	sag: 0.01, recover: 0.1, low: 120, high: 5500, resonance: 90, trim: -14.6,
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.HighPass, 180, 0.7071, 0)
		amplifier.back[0].aim(signal.LowShelf, 200, 0.7071, 10+0.24*(knobs[1]-50))
		amplifier.back[1].aim(signal.Bell, knobs[2], 0.7, -0.4*knobs[3])
		amplifier.back[2].aim(signal.HighShelf, 2200, 0.7071, 3+0.24*(knobs[4]-50))
		gain := taper(knobs[0], -20, 22)
		return amplifierSettings{gain: gain, bright: 0.25 * gain, corner: 1500, drive: 0.5,
			depth: 0.3, level: knobs[5] + 0.05*knobs[3] + levelled(knobs[0], 8, -2.9)}
	},
}
