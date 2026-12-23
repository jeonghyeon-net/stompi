package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "dimension", Title: "Wide Chorus", Group: "modulation",
		About: "Hollow and wide, without any wobble",
		New:   func() Block { return wide(newDimension()) },
		Parameters: []Parameter{
			switchKnob("mode", "Mode", 1, "1", "2", "3", "4"),
			toneKnob(12000),
			lowCutKnob(60),
			spreadKnob(40),
			percentKnob("mix", "Mix", 0, 80),
		}})
}

// dimensions are what the four buttons do: the rate, the delay and its swing
// in ms, how loud the second voice is, and the level of all.
var dimensions = [4][5]float32{
	{0.25, 1.2, 0.15, -1, 0.7}, {0.4, 2.4, 0.3, 1, 0.82}, {0.35, 5, 0.4, 1, 0.75}, {0.5, 13, 1.6, 1, 0.8},
}

// dimension widens the sound without a sweep that one can hear: a triangle
// moves the voices of the two sides against each other, so that while one is
// sharp the other is as flat, and some of each goes to the other side
// upside down. The delays are short, and what one hears is their hollow, airy comb. What is below the low cut stays as it is.
type dimension struct {
	oscillator   oscillator
	knobs        eased
	mode         eased
	delay, swing creep
	mix          [2]mixer
	sides        [2]struct {
		line  *signal.Delay
		at    [2]slide
		split signal.OnePole
		low   signal.OnePole
		air   signal.OnePole
		more  slide // of the second voice
	}
}

func newDimension() *dimension {
	dimension := &dimension{oscillator: newOscillator(0.35)}
	for s := range dimension.sides {
		dimension.sides[s].line = signal.NewDelay(Rate / 18)
		dimension.sides[s].air.Tune(2500)
	}
	return dimension
}

func (d *dimension) ProcessStereo(left, right, knobs []float32, _ *Context) {
	for len(left) > 0 {
		count := min(len(left), span)
		smoothed, mode := d.knobs.span(knobs), d.mode.span(dimensions[choice(knobs[0], 4)][:])
		phase := d.oscillator.span(mode[0], count)
		delay, swing := d.delay.span(mode[1]*Rate/1000), d.swing.span(mode[2]*Rate/1000)
		dry, wet := equal(smoothed[4] / 100)
		for s := range d.sides {
			side := &d.sides[s]
			delay := delay * (1 + float32(s)*smoothed[3]/130)
			turn := swing * signal.Triangle(phase+float32(s)*smoothed[3]/200)
			side.at[0].to(delay+turn, count)
			side.at[1].to(1.6*delay-turn, count)
			d.mix[s].to(mode[4]*dry, mode[4]*wet, count)
			side.more.to(mode[3], count)
			side.split.Tune(smoothed[2])
			side.low.Tune(smoothed[1])
		}
		samples, output, cross := left[:count], right[:count], 0.007*smoothed[3]
		for i := range samples {
			var low, high, wet [2]float32
			for s, v := range [2]float32{samples[i], output[i]} {
				side := &d.sides[s]
				low[s], high[s] = side.split.Process(v)
				side.line.Write(high[s])
				wet[s], _ = side.low.Process(side.line.Read(side.at[0].next()) + side.more.next()*side.line.Read(side.at[1].next()))
				_, air := side.air.Process(wet[s])
				wet[s] += 1.6 * air
			}
			samples[i] = low[0] + d.mix[0].next(high[0], wet[0]-cross*wet[1])
			output[i] = low[1] + d.mix[1].next(high[1], wet[1]-cross*wet[0])
		}
		left, right = left[count:], right[count:]
	}
}
