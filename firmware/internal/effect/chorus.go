package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "chorus", Title: "Chorus", Group: "modulation",
		About: "Shimmer and width, from slight to seasick",
		New:   func() Block { return wide(newChorus()) },
		Parameters: []Parameter{
			sweepRate(0.05, 10, 0.7),
			sweepSync,
			percentKnob("depth", "Depth", 0, 75),
			{Name: "delay", Title: "Delay", Unit: "ms", Min: 1, Max: 30, Default: 3.5, Log: true},
			toneKnob(7000),
			lowCutKnob(100),
			{Name: "feedback", Title: "Feedback", Unit: "%", Min: -80, Max: 80, Default: 45},
			spreadKnob(50),
			percentKnob("mix", "Mix", 0, 70),
		}})
}

// chorus mixes the sound with two copies of it on each side, a little late by
// times that a slow oscillator sweeps against each other, so that one is sharp
// while the other is flat: J. Dattorro, "Effect Design Part 2: Delay-Line
// Modulation and Chorus", Journal of the Audio Engineering Society, 1997.
type chorus struct {
	oscillator oscillator
	knobs      eased
	delay      creep // in frames
	sides      [2]struct {
		line     *signal.Delay
		at       [2]slide
		near     slide
		tint     tint
		block    signal.OffsetBlocker
		feedback slide
		mix      mixer
	}
}

func newChorus() *chorus {
	chorus := &chorus{oscillator: newOscillator(0.7)}
	for s := range chorus.sides {
		chorus.sides[s].line = signal.NewDelay(Rate * 95 / 1000)
	}
	return chorus
}

func (c *chorus) ProcessStereo(left, right, knobs []float32, context *Context) {
	frequency := sweepTarget(knobs[0], knobs[1], context)
	for len(left) > 0 {
		count := min(len(left), span)
		phase, smoothed := c.oscillator.span(frequency, count), c.knobs.span(knobs)
		delay := c.delay.span(knobs[3] * Rate / 1000)
		// no more than a good semitone each way, however fast
		swing := smoothed[2] / 100 * min(0.0045*Rate, 0.012*Rate/c.oscillator.frequency.Value, 0.8*delay)
		dry, wet := equal(smoothed[8] / 100)
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &c.sides[s]
			delay := delay * (1 + float32(s)*smoothed[7]/100)
			turn := swing * signal.Sine(phase+float32(s)*smoothed[7]/200)
			side.near.to(1.25+0.6*smoothed[2]/100*signal.Sine(phase+0.25+float32(s)*smoothed[7]/200), count)
			side.at[0].to(delay+turn, count)
			side.at[1].to(1.45*delay-turn, count)
			side.tint.tune(smoothed[5], smoothed[4])
			side.feedback.to(smoothed[6]/200, count) // the voices add up to twice the sound
			side.mix.to(dry, wet, count)
			for i, v := range samples {
				y := side.tint.process(side.line.Read(side.at[0].next()) + 0.8*side.line.Read(side.at[1].next()))
				side.line.Write(v + side.feedback.next()*signal.Tanh(side.block.Process(y)))
				samples[i] = side.mix.next(v, y*side.near.next())
			}
		}
		left, right = left[count:], right[count:]
	}
}
