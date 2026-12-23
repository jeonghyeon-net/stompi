package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "jazz", Title: "Jazz Amp", Group: "amplifier",
		About: "Dark, round and clean, for chords and quick lines",
		New:   func() Block { return newAmplifier(&jazzAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 22), switchKnob("voice", "Voice", 0, "dark", "flat", "bright"),
			percentKnob("bass", "Bass", 0, 50), percentKnob("middle", "Middle", 0, 55), percentKnob("treble", "Treble", 0, 45),
			levelParameter,
		}})
}

// jazzAmplifier has transistors and a big, slow speaker in a closed box: all of the
// body, none of the glass.
var jazzAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 1, low: 10, high: 12000, up: 1.2, down: 1.2},
		{gain: 3, low: 15, high: 12000, up: 0.4, down: 0.8},
	},
	sag: 0.01, recover: 0.1, low: 50, high: 3750, resonance: 85, voice: [3]float32{-10, 10, 3.5}, middle: 250, clean: true, trim: -12.6,
	face: [4]amplifierBell{{140, 1.5, 7}, {230, 1.3, 7}, {710, 1.5, -3.5}, {1800, 0.7, 2}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.Bell, 500, 0.7071, 0.05*(knobs[3]-55))
		amplifier.equalizer(knobs[2], knobs[3], min(knobs[4]+60*knobs[1], 110))
		amplifier.back[8].aim(signal.HighShelf, 900, 0.7071, 0.17*(knobs[4]-45)+5*knobs[1])
		amplifier.presence(10*knobs[1] - 9 + 0.2*(knobs[4]-45))
		return amplifierSettings{gain: taper(knobs[0], -17, 27), corner: 1500, drive: 2.4, sag: 0.38,
			depth: 0.8, level: knobs[5] + 0.028*(knobs[4]-45) + 1.2*knobs[1] + levelled(knobs[0], 16.0, -3.8)}
	},
}
