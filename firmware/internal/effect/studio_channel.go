package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "studio-channel", Title: "Studio Channel", Group: "amplifier",
		About: "A tube and a transformer straight into the desk",
		New:   func() Block { return &studio{amplifier: newAmplifier(&studioChannel)} },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 30), switchKnob("tone", "Tone", 3, "flat", "wide", "hollow", "smooth", "lean"),
			percentKnob("iron", "Iron", 0, 40), percentKnob("squeeze", "Squeeze", 0, 75), percentKnob("air", "Air", 0, 50), levelParameter,
		}})
}

// studio squeezes what comes in as a desk does, up to 10:1, so that a note stands still.
type studio struct {
	*amplifier
	held    detector
	squeeze ease
}

func (s *studio) Process(samples, knobs []float32, context *Context) {
	attack, release := pace(4), pace(120)
	for i, v := range samples {
		samples[i] = pressed(v, &s.held, s.squeeze.next(0.009*knobs[3]), attack, release)
	}
	s.amplifier.Process(samples, knobs, context)
}

// studioTones are the curves of the tone switch: a shelf of the lows, a bell with
// its frequency and quality, and a shelf of the highs, in dB,
// and what it needs to be as loud as the others.
var studioTones = [...]struct{ low, frequency, quality, bell, high, level float32 }{
	{0, 700, 0.5, 0, 0, -2.8},
	{9, 700, 0.35, -4, 11, -6.7},
	{-2, 550, 0.6, -26, 0, 1.4},
	{4, 3000, 0.5, -18, 0, 0.2},
	{-20, 1200, 0.5, 4, 3, -3.7},
}

// studioChannel is one tube and a transformer, which the lowest notes fill first:
// they are lifted before it and let down behind it. It has no speaker to please.
var studioChannel = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 1.5, low: 4, high: 14000, up: 1, down: 2, cathode: 0.2, below: 30},
	},
	sag: 0.01, recover: 0.2, low: 75, high: 20000, resonance: 40, trim: -7.6,
	face: [4]speakerBell{{66, 2.1, -14}, {313, 0.4, -14}, {825, 0.6, -14}, {6803, 0.4, 13}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		tone := &studioTones[choice(knobs[1], len(studioTones))]
		amplifier.front[0].aim(signal.LowShelf, 90, 0.7071, 6)
		amplifier.back[0].aim(signal.LowShelf, 90, 0.7071, 0.16*(knobs[2]-40)-6)
		amplifier.back[3].aim(signal.LowShelf, 250, 0.5, tone.low)
		amplifier.back[1].aim(signal.Bell, tone.frequency, tone.quality, tone.bell)
		amplifier.back[2].aim(signal.HighShelf, 5000, 0.7071, tone.high+0.3*(knobs[4]-50))
		return amplifierSettings{gain: taper(knobs[0], 2, 34), drive: taper(knobs[2], -8, 26), bias: 0.1,
			level: knobs[5] + tone.level + levelled(knobs[0], 8.4, -2.2) + levelled(knobs[2], 14.5, -6.0) + levelled(knobs[3], -1.1, 0.6)}
	},
}
