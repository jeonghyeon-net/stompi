package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "compressor", Title: "Studio Compressor", Group: "dynamics",
		About: "Every control of a studio compressor",
		New:   func() Block { return linked(&compressor{}) },
		Parameters: []Parameter{
			{Name: "threshold", Title: "Threshold", Unit: "dB", Min: -50, Max: -10, Default: -30},
			{Name: "ratio", Title: "Ratio", Min: 1, Max: 20, Default: 2.5, Log: true},
			{Name: "knee", Title: "Knee", Unit: "dB", Min: 0, Max: 60, Default: 10},
			{Name: "attack", Title: "Attack", Unit: "ms", Min: 0.5, Max: 250, Default: 8, Log: true},
			{Name: "release", Title: "Release", Unit: "ms", Min: 10, Max: 2000, Default: 150, Log: true},
			{Name: "low-cut", Title: "Detector low cut", Unit: "Hz", Min: 100, Max: 2500, Default: 100, Log: true},
			{Name: "makeup", Title: "Makeup", Unit: "dB", Min: 0, Max: 24, Default: 6},
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// compressor turns down what rises above the threshold, by the ratio. It
// feeds forward and hears the peak of each frame, less its lows if those
// should not pump the rest. The mix blends in the sound uncompressed.
type compressor struct {
	low                             [2]signal.StateVariable
	frequency                       glide
	cut                             detector
	threshold, slope, makeup, blend ease
}

func (c *compressor) gains(gains, left, right, knobs []float32) {
	attack, release := pace(knobs[3]), pace(knobs[4])
	makeup := signal.Gain(knobs[6])
	tune := c.frequency.aim(knobs[5])
	for i := range gains {
		if c.frequency.next() || tune {
			tune = false
			frequency := c.frequency.frequency()
			c.low[0].Tune(frequency, math.Sqrt2/2)
			c.low[1].Tune(frequency, math.Sqrt2/2)
		}
		_, _, a := c.low[0].Process(left[i])
		_, _, b := c.low[1].Process(right[i])
		over := decibels(louder(a, b)) - c.threshold.next(knobs[0])
		cut := c.cut.next(overshoot(over, c.slope.next(1-1/knobs[1]), knobs[2]), attack, release)
		gains[i] = blend(1, fromDecibels(-cut)*c.makeup.next(makeup), c.blend.next(knobs[7]/100))
	}
}
