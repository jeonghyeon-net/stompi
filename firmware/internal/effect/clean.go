package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "clean", Title: "Clean Amp", Group: "amplifier",
		About: "Wide, glassy cleans with a bright switch",
		New:   func() Block { return newAmplifier(&cleanAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 38), brightSwitch(1),
			percentKnob("bass", "Bass", 0, 45), percentKnob("middle", "Middle", 0, 50), percentKnob("treble", "Treble", 0, 55),
			percentKnob("presence", "Presence", 0, 40), levelParameter,
		}})
}

// cleanAmplifier is a glassy American amp: much headroom, and a tone stack that
// scoops the middles.
var cleanAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 1, low: 20, high: 20000, up: 1.5, down: 2.5, cathode: 0.3, below: 90},
		{gain: 5, low: 25, high: 16000, up: 1.5, down: 2.5, cathode: 0.3, below: 90},
		{gain: 1, low: 30, high: 16000, up: 1.5, down: 1.5},
	},
	stack: &stackParts{250e3, 250e3, 25e3, 100e3, 250e-12, 100e-9, 47e-9}, after: 1,
	sag: 0.01, recover: 0.1, low: 50, high: 6550, resonance: 90, voice: [3]float32{0, -9, 3}, middle: 710, clean: true, trim: -16.1,
	face: [4]amplifierBell{{130, 1.3, 7}, {210, 0.8, 8}, {1400, 1.5, 3.5}, {5100, 1.2, 6}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.HighShelf, 2000, 0.7071, 7)
		amplifier.equalizer(knobs[2], knobs[3], knobs[4])
		amplifier.presence(0.3*(knobs[5]-50) - 14*(1-knobs[1]))
		return amplifierSettings{gain: taper(knobs[0], -16, 26), bright: knobs[1] * taper(knobs[0], -8, 10), corner: 1200,
			drive: 1.8, bias: 0.06, sag: 0.56, depth: 0.7, level: knobs[6] + 0.015*(knobs[5]-40) + 0.033*(knobs[4]-55) + levelled(knobs[0], 12.5, -11.1)}
	},
}
