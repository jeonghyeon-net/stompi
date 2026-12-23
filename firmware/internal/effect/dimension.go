package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "dimension", Title: "Wide Chorus", Group: "modulation",
		About: "As if you played through a hollow tube, wide and still",
		New:   func() Block { return wide(newDimension()) },
		Parameters: []Parameter{
			switchKnob("mode", "Mode", 1, "1", "2", "3", "4"),
			toneKnob(12000),
			lowCutKnob(130),
			spreadKnob(40),
			percentKnob("mix", "Mix", 0, 80),
		}})
}

// dimensions are what the four buttons do: the rate, the delay and its swing
// in ms, how loud the second voice is, the level of all, whether the tube is
// open (1) or closed (-1), and how much it rings.
var dimensions = [4][7]float32{
	{0.25, 0.6, 0.03, 0, 1.15, -1, -0.6}, {0.4, 2, 0.08, 0.5, 0.66, -1, -0.6}, {0.35, 5, 0.08, 0, 0.7, 1, 0.6}, {0.5, 13, 0.06, 0.5, 0.75, 1, 0.35},
}

// dimension widens the sound without a sweep that one can hear: a triangle
// moves the voices of the two sides against each other, so that while one is
// sharp the other is as flat, and some of each goes to the other side
// upside down. The delays are short and ring a little as a tube does: an open
// one has all partials of its length, a closed one the odd ones only, which is
// what sounds hollow. What is below the low cut stays as it is.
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
		past  float32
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
			d.mix[s].to(mode[4]*dry, mode[4]*mode[5]*wet, count)
			side.more.to(mode[3], count)
			side.split.Tune(smoothed[2])
			side.low.Tune(smoothed[1])
		}
		samples, output, cross, ring := left[:count], right[:count], 0.007*smoothed[3], mode[6]
		for i := range samples {
			var low, high, wet [2]float32
			for s, v := range [2]float32{samples[i], output[i]} {
				side := &d.sides[s]
				low[s], high[s] = side.split.Process(v)
				side.line.Write(high[s] + ring*side.past)
				wet[s], _ = side.low.Process(side.line.Read(side.at[0].next()) + side.more.next()*side.line.Read(side.at[1].next()))
				side.past = signal.Tanh(wet[s])
				_, air := side.air.Process(wet[s])
				wet[s] += 0.3 * air
			}
			samples[i] = low[0] + d.mix[0].next(high[0], wet[0]-cross*wet[1])
			output[i] = low[1] + d.mix[1].next(high[1], wet[1]-cross*wet[0])
		}
		left, right = left[count:], right[count:]
	}
}
