package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "dimension", Title: "Wide Chorus", Group: "modulation",
		About: "Many players at once: thick, airy and wide, without a wobble",
		New:   func() Block { return wide(newDimension()) },
		Parameters: []Parameter{
			switchKnob("mode", "Mode", 1, "1", "2", "3", "4"),
			toneKnob(12000),
			lowCutKnob(130),
			spreadKnob(40),
			percentKnob("mix", "Mix", 0, 80),
		}})
}

// dimensions are what the four buttons do: the rate, the delay of the first voice and
// how far it swings in ms, how loud the third and the fourth voice are, and the level of all.
var dimensions = [4][5]float32{
	{0.35, 6, 3.1, 0, 0.82}, {0.5, 8, 4, 0.8, 0.64}, {0.45, 11, 5.5, 1, 0.58}, {0.7, 17, 6.5, 1, 0.58},
}

// dimension widens the sound without a sweep that one can hear: a triangle holds each voice
// sharp and then flat by as much, and at any time as many are sharp as flat, so that the
// sound beats as many players do, but never bends. The farther they spread,
// the longer it takes them all to come, and the more each side has of the other's. What is
// below the low cut stays as it is.
type dimension struct {
	oscillator   oscillator
	knobs        eased
	mode         eased
	delay, swing creep
	spread       creep // from 1 to 2
	mix          [2]mixer
	sides        [2]struct {
		line  *signal.Delay
		at    [4]slide
		split signal.OnePole
		low   signal.OnePole
		air   signal.OnePole
		more  slide // of the third and the fourth voice
	}
}

func newDimension() *dimension {
	dimension := &dimension{oscillator: newOscillator(0.5)}
	for s := range dimension.sides {
		dimension.sides[s].line = signal.NewDelay(Rate / 10)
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
		spread := d.spread.span(1+knobs[3]/100) - 1
		dry, wet := equal(smoothed[4] / 100)
		for s := range d.sides {
			side := &d.sides[s]
			delay := delay * (1 + 0.4*float32(s)*spread)
			for i := range side.at {
				turn := swing * [4]float32{1, -1, 0.6, -0.6}[i] * signal.Triangle(phase+0.5*float32(s)*spread+0.27*float32(i/2))
				side.at[i].to(delay*(1+[4]float32{0, 0.3, 0.75, 1.1}[i]*(0.3+1.75*spread))+turn, count)
			}
			level := mode[4] * (1.04 - 0.1*spread)
			d.mix[s].to(level*dry, level*wet, count)
			side.more.to(mode[3], count)
			side.split.Tune(smoothed[2])
			side.low.Tune(smoothed[1])
		}
		samples, output, cross := left[:count], right[:count], 0.005*smoothed[3]
		for i := range samples {
			var low, high, wet [2]float32
			for s, v := range [2]float32{samples[i], output[i]} {
				side := &d.sides[s]
				low[s], high[s] = side.split.Process(v)
				side.line.Write(high[s])
				voices := side.line.Read(side.at[0].next()) + side.line.Read(side.at[1].next())
				voices += side.more.next() * (side.line.Read(side.at[2].next()) + side.line.Read(side.at[3].next()))
				wet[s], _ = side.low.Process(voices)
				_, air := side.air.Process(wet[s])
				wet[s] += 1.1 * air
			}
			samples[i] = low[0] + d.mix[0].next(high[0], wet[0]+cross*wet[1])
			output[i] = low[1] + d.mix[1].next(high[1], wet[1]+cross*wet[0])
		}
		left, right = left[count:], right[count:]
	}
}
