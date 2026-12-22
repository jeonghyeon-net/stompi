package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "dry", Title: "Dry High-Gain Amp", Group: "amplifier",
		About: "Hard, exact gain with a growl in the middles",
		New:   func() Block { return newAmplifier(&dryAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 55), switchKnob("contour", "Contour", 0, "off", "on"),
			percentKnob("bass", "Bass", 0, 50), percentKnob("middle", "Middle", 0, 60), percentKnob("treble", "Treble", 0, 50),
			percentKnob("presence", "Presence", 0, 45), percentKnob("master", "Master", 0, 35), levelParameter,
		}})
}

// dryAmplifier is a German amp: the lows go before the first of four tubes, all of which
// bend both sides alike, and a stiff supply gives every note the same hard edge.
var dryAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 2, low: 110, high: 16000, up: 1, down: 1.1, cathode: 0.8, below: 400},
		{gain: 6, low: 150, high: 12000, up: 1, down: 1.1, cathode: 0.4, below: 300},
		{gain: 6, low: 120, high: 9000, up: 1, down: 1.1},
		{gain: 4, low: 40, high: 12000, up: 1, down: 1},
	},
	stack: &stackParts{250e3, 1e6, 25e3, 47e3, 470e-12, 22e-9, 22e-9}, after: 3,
	sag: 0.004, recover: 0.04, low: 20, high: 7400, resonance: 110, voice: [3]float32{15, 14.5, 0.9}, middle: 1160, trim: -33.8,
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.HighPass, 160, 0.7071, 0)
		amplifier.equalizer(knobs[2]+0.5*(100-knobs[2])*knobs[1], knobs[3]*(1-0.7*knobs[1]), knobs[4])
		amplifier.presence(0.14*knobs[5] + 7*knobs[1])
		gain := taper(knobs[0], -18, 30)
		return amplifierSettings{gain: gain, bright: 0.6 * gain, corner: 900, drive: taper(knobs[6], -16, 20),
			depth: 0.2 + 2*knobs[6]/100, level: knobs[7] + levelled(knobs[0], 4.9, -0.9) + levelled(knobs[6], 11.6, -4.9)}
	},
}
