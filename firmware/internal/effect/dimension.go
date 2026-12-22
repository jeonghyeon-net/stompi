package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "dimension", Title: "Wide Chorus", Group: "modulation",
		About: "Width without any wobble",
		New:   func() Block { return wide(newDimension()) },
		Parameters: []Parameter{
			switchKnob("mode", "Mode", 2, "1", "2", "3", "4"),
			toneKnob(9000),
			lowCutKnob(200),
			spreadKnob(100),
			percentKnob("mix", "Mix", 0, 75),
		}})
}

// dimensions are what the four buttons do: the rate, the delay and its swing
// in ms, and how loud the second voice is.
var dimensions = [4][4]float32{
	{0.25, 1.2, 0.4, 0}, {0.5, 2.5, 0.9, 0.3}, {0.35, 4, 2, 0.6}, {0.6, 9, 4, 1},
}

// dimension widens the sound without a sweep that one can hear: a triangle
// moves the voices of the two sides against each other, so that while one is
// sharp the other is as flat, and a little of each goes to the other side
// upside down.
type dimension struct {
	oscillator   oscillator
	knobs        eased
	mode         eased
	delay, swing creep
	mix          [2]mixer
	sides        [2]struct {
		line *signal.Delay
		at   [2]slide
		tint tint
		more slide // of the second voice
	}
}

func newDimension() *dimension {
	dimension := &dimension{oscillator: newOscillator(0.35)}
	for s := range dimension.sides {
		dimension.sides[s].line = signal.NewDelay(Rate / 18)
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
			d.mix[s].to(dry, wet, count)
			side.more.to(mode[3], count)
			side.tint.tune(smoothed[2], smoothed[1])
		}
		samples, output, cross := left[:count], right[:count], 0.003*smoothed[3]
		for i := range samples {
			var wet [2]float32
			for s, v := range [2]float32{samples[i], output[i]} {
				side := &d.sides[s]
				side.line.Write(v)
				wet[s] = side.tint.process(side.line.Read(side.at[0].next())+side.more.next()*side.line.Read(side.at[1].next())) * 1.6
			}
			samples[i] = d.mix[0].next(samples[i], wet[0]-cross*wet[1])
			output[i] = d.mix[1].next(output[i], wet[1]-cross*wet[0])
		}
		left, right = left[count:], right[count:]
	}
}
