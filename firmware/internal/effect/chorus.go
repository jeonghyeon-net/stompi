package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "chorus", Title: "Chorus", Group: "modulation",
		About: "Clean guitars under water: bright, wet and swirling",
		New:   func() Block { return wide(newChorus()) },
		Parameters: []Parameter{
			sweepRate(0.05, 10, 1.4),
			sweepSync,
			percentKnob("depth", "Depth", 0, 60),
			{Name: "delay", Title: "Delay", Unit: "ms", Min: 1, Max: 30, Default: 5, Log: true},
			toneKnob(12000),
			lowCutKnob(25),
			{Name: "feedback", Title: "Feedback", Unit: "%", Min: -95, Max: 95, Default: 50},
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
	delay      creep // in frames
	sides      [2]struct {
		line     *signal.Delay
		at       [2]slide
		split    [2]signal.OnePole
		low      signal.OnePole
		bright   signal.OnePole
		block    signal.OffsetBlocker
		feedback slide
		mix      mixer
	}
}

func newChorus() *chorus {
	chorus := &chorus{oscillator: newOscillator(1.4)}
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
		swing := depth * (0.3 + 1.7*depth) * min(0.003*Rate, 0.006*Rate/c.oscillator.frequency.Value, 0.7*delay)
		dry, wet := equal(smoothed[8] / 100)
		// voices that sway as one add up, and so does what is fed back
		one := max(1-smoothed[7]/30, 0)
		back := smoothed[6] / 125 * (1.1 + 0.15*one)
		level := 1 - min(1.5*smoothed[8]/100, 1)*(1-0.85*float32(math.Sqrt(float64(1-back*back))))
		dry, wet = level*dry, level*wet*(1.1-0.17*one)
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &c.sides[s]
			delay := delay * (1 + float32(s)*smoothed[7]/100)
			turn := swing * signal.Sine(phase+float32(s)*smoothed[7]/200)
			side.at[0].to(delay+turn, count)
			// the farther they spread, the more the second voice goes its own way
			second := swing * signal.Sine(phase+float32(s)*smoothed[7]/200+min(smoothed[7]/100, 0.5))
			side.at[1].to(delay*(1+smoothed[7]/80)+second, count)
			side.split[0].Tune(smoothed[5])
			side.split[1].Tune(smoothed[5])
			side.low.Tune(smoothed[4])
			side.feedback.to(smoothed[6]/200, count) // the voices add up to twice the sound
			side.mix.to(dry, wet, count)
			for i, v := range samples {
				_, high := side.split[0].Process(v)
				_, high = side.split[1].Process(high)
				low := v - high
				y, _ := side.low.Process(side.line.Read(side.at[0].next()) + 0.9*side.line.Read(side.at[1].next()))
				side.line.Write(high + side.feedback.next()*signal.Tanh(side.block.Process(y)))
				_, sparkle := side.bright.Process(y)
				samples[i] = low + side.mix.next(high, y+0.3*sparkle)
			}
		}
		left, right = left[count:], right[count:]
	}
}
