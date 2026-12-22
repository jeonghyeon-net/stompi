package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "hard-rock", Title: "Hard Rock Amp", Group: "amplifier",
		About: "Bright, snarling eighties gain that cuts through",
		New:   func() Block { return newAmplifier(&hardRockAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 62),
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
	sag: 0.008, recover: 0.08, low: 70, high: 2200, resonance: 105, voice: [3]float32{-11.4, -14, -3}, middle: 410, trim: -13.7,
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.LowShelf, 200, 0.7071, 0.15*(knobs[1]-50))
		amplifier.front[1].aim(signal.Bell, 650, 0.7071, 0.08*(knobs[2]-65))
		amplifier.equalizer(knobs[1], knobs[2], knobs[3])
		amplifier.presence(0.14*knobs[4] + 0.05*(knobs[3]-55))
		return amplifierSettings{gain: taper(knobs[0], -26, 20), bright: taper(knobs[0], -14, 22), corner: 700, drive: taper(knobs[5], -16, 20),
			sag: 0.4, depth: 0.2 + 2*knobs[5]/100, level: knobs[6] + levelled(knobs[0], 5.1, -1.9) + levelled(knobs[5], 8.8, -2.6)}
	},
}
