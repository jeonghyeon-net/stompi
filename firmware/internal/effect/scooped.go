package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "scooped", Title: "Scooped Amp", Group: "amplifier",
		About: "A wall of loose lows and sizzle, with the middles scooped out",
		New:   func() Block { return newAmplifier(&scoopedAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 46), percentKnob("loose", "Looseness", 0, 75),
			percentKnob("bass", "Bass", 0, 50), percentKnob("middle", "Middle", 0, 30), percentKnob("treble", "Treble", 0, 55),
			percentKnob("presence", "Presence", 0, 45), percentKnob("master", "Master", 0, 40), levelParameter,
		}})
}

// scoopedAmplifier lets the lows into its four tubes, takes the middles out after them,
// and feeds its power amp from rectifier tubes, which give in under every chug.
var scoopedAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 2, low: 30, high: 16000, up: 1, down: 1.5, cathode: 0.4, below: 90},
		{gain: 5, low: 50, high: 10000, up: 1, down: 1.3, cathode: 0.2, below: 120, charge: 1},
		{gain: 5, low: 40, high: 12000, up: 1.4, down: 0.6},
		{gain: 3, low: 30, high: 14000, up: 1.1, down: 1.1},
	},
	stack: &stackParts{250e3, 1e6, 25e3, 47e3, 500e-12, 20e-9, 20e-9}, after: 3,
	sag: 0.025, recover: 0.15, low: 49, high: 7050, resonance: 75, voice: [3]float32{1, -8.5, 5.5}, middle: 880, trim: -21.5,
	face: [4]amplifierBell{{170, 1.3, -0.5}, {470, 1.3, 1}, {810, 1.4, -3.5}, {4400, 1.5, 8.5}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		loose := knobs[1] / 100
		amplifier.front[0].aim(signal.HighPass, 360*signal.Exp2(-3.4*loose), 0.7071, 0)
		amplifier.equalizer(knobs[2], knobs[3], knobs[4])
		amplifier.presence(0.3 * (knobs[5] - 45))
		gain := taper(knobs[0], -22, 30)
		return amplifierSettings{gain: gain, bright: 0.5 * gain, corner: 1200, drive: amplifier.master(knobs[6], -16, 18),
			sag: 1.5 * loose, depth: 0.5 + 2.5*loose, level: knobs[7] + 0.021*(knobs[5]-45) + 0.033*(knobs[4]-55) + 0.030*(knobs[3]-30) - 0.015*(knobs[2]-50) + levelled(knobs[0], 8.2, 0.0) + levelled(knobs[6], 13.2, -5.2)}
	},
}
