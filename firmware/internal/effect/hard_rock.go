package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "hard-rock", Title: "Hard Rock Amp", Group: "amplifier",
		About: "Bright, snarling eighties gain that cuts through",
		New:   func() Block { return newAmplifier(&hardRockAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 70),
			percentKnob("bass", "Bass", 0, 50), percentKnob("middle", "Middle", 0, 65), percentKnob("treble", "Treble", 0, 55),
			percentKnob("presence", "Presence", 0, 45), percentKnob("master", "Master", 0, 45), levelParameter,
		}})
}

// hardRockAmplifier is a British amp with a master volume: its second tube rests so
// cold that it cuts half of every wave off, and small capacitors keep the lows out.
var hardRockAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 3.8, low: 40, high: 8000, up: 1, down: 1.5, cathode: 0.7, below: 200},
		{gain: 5, low: 60, high: 7000, up: 2, down: 0.25},
		{gain: 3.8, low: 40, high: 9000, up: 1, down: 1.3},
	},
	stack: &stackParts{220e3, 1e6, 22e3, 33e3, 470e-12, 22e-9, 22e-9}, after: 3,
	sag: 0.008, recover: 0.08, low: 50, high: 2600, resonance: 105, voice: [3]float32{-10, -10, -1.5}, middle: 580, trim: -20.5,
	face: [4]amplifierBell{{150, 0.8, 6.5}, {440, 1.0, -9.5}, {1700, 1.4, 10}, {3700, 1.2, 10}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.LowShelf, 200, 0.7071, 0.2*(knobs[1]-50))
		amplifier.front[1].aim(signal.Bell, 650, 0.7071, 4+0.08*(knobs[2]-65))
		amplifier.front[2].aim(signal.Bell, 2000, 0.7071, 3)
		amplifier.front[3].aim(signal.LowPass, 3000, 0.7071, 0)
		amplifier.equalizer(knobs[1], knobs[2], knobs[3])
		amplifier.presence(0.3*(knobs[4]-45) + 0.1*(knobs[3]-55))
		return amplifierSettings{gain: taper(knobs[0], -26, 20), bright: taper(knobs[0], -19, 17), corner: 700, drive: amplifier.master(knobs[5], -16, 20),
			sag: 0.2, depth: 0.2 + 2*knobs[5]/100, level: knobs[6] + 0.029*(knobs[3]-55) + 0.030*(knobs[2]-65) + 0.037*(knobs[1]-50) + levelled(knobs[0], 5.0, -0.1) + levelled(knobs[5], 11.9, -3.6)}
	},
}
