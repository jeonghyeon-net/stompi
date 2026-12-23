package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "flip-top", Title: "Flip-Top Bass Amp", Group: "amplifier",
		About: "Round, warm bass of the old studios, soft on top",
		New:   func() Block { return newAmplifier(&flipTopAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Volume", 0, 58), percentKnob("bass", "Bass", 0, 50), percentKnob("treble", "Treble", 0, 45),
			percentKnob("sag", "Sag", 0, 50), levelParameter,
		}})
}

// flipTopAmplifier is a small combo of the sixties for the bass: tubes of high gain
// that bend early and softly, wide tone controls about 40 Hz and 5 kHz, and
// a power amp that sags.
var flipTopAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 2, low: 6, high: 12000, up: 1, down: 1.7, cathode: 0.3, below: 40},
		{gain: 2, low: 8, high: 9000, up: 1, down: 1.5, cathode: 0.3, below: 40, charge: 1},
	},
	sag: 0.03, recover: 0.25, low: 52, high: 2600, resonance: 45, trim: -14.9,
	face: [4]speakerBell{{96, 1.9, 14}, {326, 1.0, -9.5}, {1826, 0.4, -9}, {8336, 0.4, -14}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		bass, treble := 0.3*(knobs[1]-50), 0.5*(knobs[2]-50)
		amplifier.front[0].aim(signal.LowShelf, 160, 0.5, 0.5*bass)
		amplifier.front[1].aim(signal.HighShelf, 1500, 0.5, 0.5*treble)
		amplifier.back[0].aim(signal.LowShelf, 100, 0.5, 2+0.5*bass)
		amplifier.back[1].aim(signal.HighShelf, 1500, 0.5, 0.5*treble)
		amplifier.back[2].aim(signal.Bell, 320, 0.6, 10)
		sagging := knobs[3] * knobs[3] / 1e4
		return amplifierSettings{gain: taper(knobs[0], -13, 20), drive: 1.6, bias: 0.3, sag: 320 * sagging * sagging, depth: 0.8, level: knobs[4] + levelled(knobs[0], 7.4, -0.1)}
	},
}
