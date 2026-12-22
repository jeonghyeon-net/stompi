package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "direct", Title: "Direct Preamp", Group: "amplifier",
		About: "Straight into the mixing desk: clear, or torn to fuzz",
		New:   func() Block { return newAmplifier(&directAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 80), percentKnob("bass", "Bass", 0, 50),
			percentKnob("middle", "Middle", 0, 65), frequencyKnob("frequency", "Middle frequency", 300, 5000, 2500),
			percentKnob("treble", "Treble", 0, 55), levelParameter,
		}})
}

// directAmplifier is the channel of a desk without any speaker in mind: transformers,
// transistors that clip both sides hard, and its equalizer.
var directAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 1, low: 25, high: 20000, up: 1.2, down: 1},
		{gain: 5, low: 20, high: 20000, up: 0.8, down: 1.2},
	},
	sag: 0.01, recover: 0.1, low: 25, high: 16000, resonance: 60, trim: -10.7,
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.back[0].aim(signal.LowShelf, 150, 0.7071, 0.24*(knobs[1]-50))
		amplifier.back[1].aim(signal.Bell, knobs[3], 0.8, 0.24*(knobs[2]-50))
		amplifier.back[2].aim(signal.HighShelf, 5000, 0.7071, 4+0.3*(knobs[4]-50))
		amplifier.back[3].aim(signal.Bell, 500, 0.7, -5)
		return amplifierSettings{gain: taper(knobs[0], -20, 30), corner: 1000, drive: 0.6,
			level: knobs[5] + levelled(knobs[0], 18.9, -9)}
	},
}
