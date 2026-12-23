package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "chorus", Title: "Chorus", Group: "modulation",
		About: "Clean guitars under water: bright, wet and swirling",
		New:   func() Block { return wide(newChorus()) },
		Parameters: []Parameter{
			sweepRate(0.05, 10, 0.9),
			sweepSync,
			percentKnob("depth", "Depth", 0, 60),
			{Name: "delay", Title: "Delay", Unit: "ms", Min: 1, Max: 30, Default: 3, Log: true},
			toneKnob(12000),
			lowCutKnob(50),
			{Name: "feedback", Title: "Feedback", Unit: "%", Min: -95, Max: 95, Default: 45},
			spreadKnob(50),
			percentKnob("mix", "Mix", 0, 60),
		}})
}

// chorus mixes the sound with two copies of it on each side, a little late by
// times that a slow oscillator sweeps against each other, so that one is sharp
// while the other is flat: J. Dattorro, "Effect Design Part 2: Delay-Line
// Modulation and Chorus", Journal of the Audio Engineering Society, 1997. What
// is below the low cut stays as it is, so that the lows neither sway nor thin out.
type chorus struct {
	oscillator oscillator
	knobs      eased
	distance   distance
	delay      creep // in frames
	sides      [2]struct {
		line     *signal.Delay
		at       [2]slide
		split    signal.OnePole
		low      signal.OnePole
		bright   signal.OnePole
		block    signal.OffsetBlocker
		feedback slide
		mix      mixer
	}
}

func newChorus() *chorus {
	chorus := &chorus{oscillator: newOscillator(0.8)}
	for s := range chorus.sides {
		chorus.sides[s].line = signal.NewDelay(Rate * 95 / 1000)
		chorus.sides[s].bright.Tune(3000)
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
		depth := smoothed[2] / 100
		swing := (depth + beyond(depth, 0.6)) * min(0.003*Rate, 0.006*Rate/c.oscillator.frequency.Value, 0.7*delay)
		dry, wet := equal(smoothed[8] / 100)
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &c.sides[s]
			delay := delay * (1 + float32(s)*smoothed[7]/100)
			turn := swing * signal.Sine(phase+float32(s)*smoothed[7]/200)
			side.at[0].to(delay+turn, count)
			// the farther they spread, the more the second voice goes its own way
			second := swing * signal.Sine(phase+float32(s)*smoothed[7]/200+smoothed[7]/200)
			side.at[1].to(delay*(1+smoothed[7]/110)+second, count)
			side.split.Tune(smoothed[5])
			side.low.Tune(smoothed[4])
			side.feedback.to(smoothed[6]/140, count) // the voices add up to twice the sound
			side.mix.to(dry, wet, count)
			for i, v := range samples {
				low, high := side.split.Process(v)
				y, _ := side.low.Process(side.line.Read(side.at[0].next()) + 0.6*side.line.Read(side.at[1].next()))
				side.line.Write(high + side.feedback.next()*signal.Tanh(side.block.Process(y)))
				_, sparkle := side.bright.Process(y)
				samples[i] = low + side.mix.next(high, 0.9*(y+sparkle))
			}
		}
		c.distance.process(left[:count], right[:count], 1.5*beyond(smoothed[7]/100, 0.5))
		left, right = left[count:], right[count:]
	}
}
