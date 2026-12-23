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
	attack, release := pace(4), pace(70)
	for i, v := range samples {
		samples[i] = pressed(v, &s.held, s.squeeze.next(0.0099*knobs[3]), attack, release)
	}
	s.amplifier.Process(samples, knobs, context)
	for i, v := range samples { // the air of a distortion would jump out
		samples[i] = bounded(v, 0.45, 0.8)
	}
}

// studioTones are the curves of the tone switch: a shelf of the lows, a bell with
// its frequency and quality, a shelf of the highs, and what makes it as loud, in dB.
var studioTones = [...]struct{ low, frequency, quality, bell, high, level float32 }{
	{0, 700, 0.5, 0, 0, 2.8},
	{9, 700, 0.35, -4, 9, 2.4},
	{-2, 550, 0.6, -26, 0, 3},
	{4, 3000, 0.5, -18, 0, 0},
	{-20, 1200, 0.5, 4, 3, 3.2},
}

// studioChannel is one tube and a transformer, which the lowest notes fill first:
// they are lifted before it and let down behind it. It has no speaker to please.
var studioChannel = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 1.5, low: 4, high: 14000, up: 1, down: 2, cathode: 0.2, below: 30},
	},
	sag: 0.01, recover: 0.2, low: 50, high: 20000, resonance: 40, clean: true, trim: -15.8,
	face: [4]amplifierBell{{67, 1.1, -11.5}, {330, 0.4, -14}, {830, 0.7, -13}, {6900, 0.4, 14}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		tone := &studioTones[choice(knobs[1], len(studioTones))]
		amplifier.front[0].aim(signal.LowShelf, 90, 0.7071, 6)
		amplifier.back[0].aim(signal.LowShelf, 90, 0.7071, 0.16*(knobs[2]-40)-6)
		amplifier.back[3].aim(signal.LowShelf, 250, 0.5, tone.low)
		amplifier.back[1].aim(signal.Bell, tone.frequency, tone.quality, tone.bell)
		amplifier.back[2].aim(signal.HighShelf, 5000, 0.7071, tone.high+0.26*(knobs[4]-50))
		return amplifierSettings{gain: taper(knobs[0], 2, 34), drive: taper(knobs[2], -8, 26), bias: 0.1,
			level: knobs[5] + tone.level + levelled(knobs[0], 8.3, -3.5) + levelled(knobs[2], 11.8, -3.5) + levelled(knobs[3], -0.9, 0.3)}
	},
}
