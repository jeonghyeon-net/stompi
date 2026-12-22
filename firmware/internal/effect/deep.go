package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "deep", Title: "Deep Amp", Group: "amplifier",
		About: "Huge lows that growl when pushed",
		New:   func() Block { return newAmplifier(&deepAmp) },
		Params: []Param{
			percentKnob("gain", "Gain", 0, 60), switchKnob("low", "Ultra low", 0, "off", "on"), switchKnob("high", "Ultra high", 0, "off", "on"),
			percentKnob("bass", "Bass", 0, 60), percentKnob("middle", "Middle", 0, 75),
			switchKnob("frequency", "Middle frequency", 2, "220 Hz", "450 Hz", "800 Hz", "1600 Hz", "3000 Hz"),
			percentKnob("treble", "Treble", 0, 40), percentKnob("master", "Master", 0, 50), levelParam,
		}})
}

var deepMids = [...]float32{220, 450, 800, 1600, 3000}

// deepAmp is a big tube amp with full lows that growl when pushed.
var deepAmp = ampCircuit{
	tubes: []ampTube{
		{gain: 1.5, low: 10, high: 9000, up: 1, down: 1.8, cathode: 0.2, below: 40},
		{gain: 2.5, low: 12, high: 7000, up: 1, down: 1.6, cathode: 0.2, below: 40, charge: 1},
		{gain: 1.5, low: 12, high: 7000, up: 1, down: 1},
	},
	sag: 0.02, recover: 0.15, low: 22, high: 6000, resonance: 60, trim: -14,
	set: func(a *amplifier, p []float32) ampSettings {
		a.front[0].aim(signal.LowShelf, 120, 0.7071, 0.2*(p[3]-50))
		a.front[1].aim(signal.HighShelf, 2000, 0.7071, 0.3*(p[6]-50)+10*p[2])
		a.back[0].aim(signal.Bell, deepMids[choice(p[5], len(deepMids))], 1.4, 0.36*(p[4]-50))
		a.back[1].aim(signal.LowShelf, 120, 0.7071, 8+0.2*(p[3]-50)+8*p[1])
		a.back[2].aim(signal.Bell, 500, 0.8, -12*p[1])
		return ampSettings{gain: taper(p[0], -18, 24), drive: taper(p[7], -16, 14), sag: 0.8, depth: 1,
			level: p[8] + between(p[0], 10, -11) + between(p[7], 7, -7)}
	},
}
