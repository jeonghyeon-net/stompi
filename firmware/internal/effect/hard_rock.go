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
		{gain: 2, low: 70, high: 16000, up: 1, down: 1.5, cathode: 1, below: 300},
		{gain: 5, low: 120, high: 8000, up: 1.6, down: 0.45},
		{gain: 5, low: 60, high: 14000, up: 1, down: 1.3, charge: 1},
	},
	stack: &stackParts{220e3, 1e6, 22e3, 33e3, 470e-12, 22e-9, 22e-9}, after: 3,
	sag: 0.008, recover: 0.08, low: 160, high: 2600, resonance: 105, voice: [3]float32{-4.5, -4.5, -0.5}, middle: 445, trim: -26.7,
	face: [4]speakerBell{{154, 2.1, -1}, {382, 1.7, -3.5}, {1830, 0.8, 10.5}, {3751, 1.0, 11}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.LowShelf, 200, 0.7071, 0.15*(knobs[1]-50))
		amplifier.front[1].aim(signal.Bell, 650, 0.7071, 0.08*(knobs[2]-65))
		amplifier.front[2].aim(signal.Bell, 2000, 0.7071, 6)
		amplifier.equalizer(knobs[1], knobs[2], knobs[3])
		amplifier.presence(0.3*(knobs[4]-45) + 0.1*(knobs[3]-55))
		return amplifierSettings{gain: taper(knobs[0], -26, 20), bright: taper(knobs[0], -14, 22), corner: 700, drive: amplifier.master(knobs[5], -16, 20),
			sag: 0.4, depth: 0.2 + 2*knobs[5]/100, level: knobs[6] + levelled(knobs[0], 5.0, 0.9) + levelled(knobs[5], 7.9, 2.9)}
	},
}
