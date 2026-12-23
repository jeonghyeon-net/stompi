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
	sag: 0.01, recover: 0.1, low: 160, high: 4200, resonance: 85, voice: [3]float32{1.5, 9, -1.5}, middle: 300, trim: -26.4,
	face: [4]speakerBell{{167, 1.0, 4.5}, {180, 0.6, 4.5}, {1196, 1.3, -3}, {1800, 0.8, -2}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.Bell, 500, 0.7071, 0.05*(knobs[3]-55))
		amplifier.equalizer(knobs[2], knobs[3], knobs[4]+90*knobs[1])
		amplifier.presence(16*knobs[1] - 9 + 0.5*(knobs[4]-45))
		return amplifierSettings{gain: taper(knobs[0], -16, 25), corner: 1500, drive: 2.4, sag: 0.8,
			depth: 0.8, level: knobs[5] + 2.2*knobs[1] + levelled(knobs[0], 14.3, -2.4)}
	},
}
