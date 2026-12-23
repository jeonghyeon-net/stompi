package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "studio-channel", Title: "Studio Channel", Group: "amplifier",
		About: "A tube and a transformer straight into the desk",
		New:   func() Block { return newAmplifier(&studioChannel) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 30), switchKnob("tone", "Tone", 3, "flat", "wide", "hollow", "smooth", "lean"),
			percentKnob("iron", "Iron", 0, 40), percentKnob("squeeze", "Squeeze", 0, 75), percentKnob("air", "Air", 0, 50), levelParameter,
		}})
}

// studioTones are the curves of the tone switch: a shelf of the lows, a bell with
// its frequency and quality, and a shelf of the highs, in dB,
// and what it needs to be as loud as the others.
var studioTones = [...]struct{ low, frequency, quality, bell, high, level float32 }{
	{0, 700, 0.5, 0, 0, 0.8},
	{3, 700, 0.35, -10, 3, 4},
	{2, 700, 0.7, -24, 0, 5.5},
	{3, 3500, 0.8, -11, 4, 0.2},
	{-16, 700, 0.5, 0, 1, 6},
}

// studioChannel is one tube and a transformer, which the lowest notes fill first:
// they are lifted before it and let down behind it. It has no speaker to please.
var studioChannel = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 1.5, low: 4, high: 14000, up: 1, down: 2, cathode: 0.2, below: 30},
	},
	sag: 0.01, recover: 0.2, low: 200, high: 20000, resonance: 40, trim: 18.6,
	face: [4]speakerBell{{260, 0.4, -16}, {777, 0.5, -15}, {1477, 0.4, -10}, {4151, 2.5, 7}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		tone := &studioTones[choice(knobs[1], len(studioTones))]
		amplifier.front[0].aim(signal.LowShelf, 90, 0.7071, 6)
		amplifier.back[0].aim(signal.LowShelf, 90, 0.7071, -6)
		amplifier.back[3].aim(signal.LowShelf, 250, 0.5, tone.low)
		amplifier.back[1].aim(signal.Bell, tone.frequency, tone.quality, tone.bell)
		amplifier.back[2].aim(signal.HighShelf, 5000, 0.7071, tone.high+0.35*(knobs[4]-50))
		return amplifierSettings{gain: taper(knobs[0], -6, 22), drive: taper(knobs[2], -3, 18), bias: 0.1, sag: 0.006 * knobs[3] * knobs[3],
			level: knobs[5] + tone.level + levelled(knobs[0], 9, -3.8) + levelled(knobs[2], 6.5, -2.4)}
	},
}
