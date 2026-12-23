package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "deep", Title: "Deep Amp", Group: "amplifier",
		About: "Huge lows that growl when pushed",
		New:   func() Block { return newAmplifier(&deepAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 64), switchKnob("low", "Ultra low", 0, "off", "on"), switchKnob("high", "Ultra high", 0, "off", "on"),
			percentKnob("bass", "Bass", 0, 60), percentKnob("middle", "Middle", 0, 76),
			switchKnob("frequency", "Middle frequency", 2, "220 Hz", "450 Hz", "800 Hz", "1600 Hz", "3000 Hz"),
			percentKnob("treble", "Treble", 0, 50), percentKnob("master", "Master", 0, 50), levelParameter,
		}})
}

var deepMiddles = [...]float32{220, 450, 800, 1600, 3000}

// deepAmplifier is a big tube amp with full lows that growl when pushed.
var deepAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 1.5, low: 10, high: 9000, up: 1, down: 1.8, cathode: 0.2, below: 40},
		{gain: 2.5, low: 12, high: 7000, up: 1, down: 1.6, cathode: 0.2, below: 40, charge: 1},
		{gain: 1.5, low: 12, high: 7000, up: 1, down: 1},
	},
	sag: 0.02, recover: 0.15, low: 50, high: 2600, resonance: 60, trim: -9.7,
	face: [4]amplifierBell{{110, 1.4, 10}, {660, 0.8, -6.5}, {1400, 1.5, 7.5}, {9000, 1.1, -3.5}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.LowShelf, 120, 0.7071, 0.14*(knobs[3]-50))
		amplifier.front[1].aim(signal.HighShelf, 2000, 0.7071, 0.3*(knobs[6]-50)+20*knobs[2])
		amplifier.back[0].aim(signal.Bell, deepMiddles[choice(knobs[5], len(deepMiddles))], 1.6, 0.75*(knobs[4]-50))
		amplifier.back[1].aim(signal.LowShelf, 120, 0.7071, 2+0.14*(knobs[3]-50)+6*knobs[1])
		amplifier.back[2].aim(signal.Bell, 500, 0.8, -12*knobs[1])
		amplifier.back[3].aim(signal.HighShelf, 1800, 0.7071, 0.24*(knobs[6]-50)+6*knobs[2])
		return amplifierSettings{gain: taper(knobs[0], -18, 24), drive: amplifier.master(knobs[7], -16, 18), sag: 0.5, depth: 1,
			level: knobs[8] + 0.027*(knobs[6]-50) + 0.024*(knobs[4]-76) - 0.03*(knobs[3]-60) + levelled(knobs[0], 16.2, -5.2) + levelled(knobs[7], 15.1, -6.6)}
	},
}
