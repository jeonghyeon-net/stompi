package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "modern", Title: "Modern Amp", Group: "amplifier",
		About: "Tight and heavy, with depth and presence",
		New:   func() Block { return newAmplifier(&modernAmp) },
		Params: []Param{
			percentKnob("gain", "Gain", 0, 50),
			{Name: "tight", Title: "Tight", Unit: "Hz", Min: 30, Max: 1200, Default: 150, Log: true},
			percentKnob("bass", "Bass", 0, 55), percentKnob("middle", "Middle", 0, 25), percentKnob("treble", "Treble", 0, 65),
			percentKnob("presence", "Presence", 0, 55), percentKnob("depth", "Depth", 0, 60),
			percentKnob("master", "Master", 0, 35), levelParam,
		}})
}

// modernAmp is for metal: the lows go before four tubes in a row and come back
// after them, from the tone stack and the depth of the power amp.
var modernAmp = ampCircuit{
	tubes: []ampTube{
		{gain: 2, low: 60, high: 16000, up: 1, down: 1.5, cathode: 0.6, below: 200},
		{gain: 6, low: 100, high: 9000, up: 1, down: 1.2, cathode: 0.6, below: 250},
		{gain: 5, low: 100, high: 8000, up: 1, down: 1.4, cathode: 0.4, below: 200},
		{gain: 4, low: 30, high: 14000, up: 1.2, down: 1.2},
	},
	stack: &stackParts{250e3, 1e6, 25e3, 47e3, 500e-12, 20e-9, 20e-9}, after: 3,
	sag: 0.005, recover: 0.05, low: 30, high: 9000, resonance: 85, voice: [3]float32{6, -7, 1}, trim: -21,
	set: func(a *amplifier, p []float32) ampSettings {
		a.front[0].aim(signal.HighPass, p[1], 0.7071, 0)
		a.eq(p[2], p[3], p[4])
		a.presence(0.14 * p[5])
		gain := taper(p[0], -14, 30)
		return ampSettings{gain: gain, bright: 0.4 * gain, corner: 1000, drive: taper(p[7], -16, 14),
			sag: 0.1, depth: 4 * p[6] / 100, level: p[8] + between(p[0], 4, -4) + between(p[7], 3, -5)}
	},
}
