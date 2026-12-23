package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "clear-bass", Title: "Clear Bass Amp", Group: "amplifier",
		About: "Fast and clean from the lowest string to the snap",
		New:   func() Block { return newAmplifier(&clearBassAmplifier) },
		Parameters: []Parameter{
			switchKnob("contour", "Contour", 0, "off", "on"),
			percentKnob("bass", "Bass", 0, 55), percentKnob("middle", "Middle", 0, 72),
			frequencyKnob("frequency", "Middle frequency", 100, 4000, 900),
			percentKnob("treble", "Treble", 0, 55), percentKnob("growl", "Growl", 0, 30), levelParameter,
		}})
}

// clearBassAmplifier is made of transistors: nothing bends until the growl, a boost
// after the equalizer, drives the power amp. Its contour takes out 500 Hz.
var clearBassAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 1, low: 5, high: 22000, up: 3, down: 3},
	},
	sag: 0.005, recover: 0.05, low: 24, high: 15300, resonance: 60, clean: true, trim: -7.0,
	face: [4]amplifierBell{{92, 1.5, 10}, {280, 1.0, -10}, {760, 1.5, -2}, {1800, 1.5, 2.5}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.LowShelf, 150, 0.7071, 0.3*(knobs[1]-50))
		amplifier.front[1].aim(signal.Bell, knobs[3], 0.9, 0.4*(knobs[2]-50))
		amplifier.front[2].aim(signal.HighShelf, 3000, 0.7071, 0.32*(knobs[4]-50))
		amplifier.front[3].aim(signal.HighShelf, 6000, 0.7071, 8)
		amplifier.back[0].aim(signal.Bell, 500, 0.6, -12*knobs[0])
		amplifier.back[1].aim(signal.Bell, 1100, 0.6, 7)
		amplifier.back[2].aim(signal.HighShelf, 5000, 0.7071, 7)
		return amplifierSettings{gain: 1, drive: taper(knobs[5], 0, 42), bias: 0.00001 * knobs[5] * knobs[5], sag: 0.05,
			level: knobs[6] + 0.019*(knobs[4]-55) + 0.016*(knobs[2]-72) + 0.031*(knobs[1]-55) + levelled(knobs[5], 14.9, -6.0)}
	},
}
