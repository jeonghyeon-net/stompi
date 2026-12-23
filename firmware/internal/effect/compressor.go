package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "compressor", Title: "Studio Compressor", Group: "dynamics",
		About: "Lets the pick knock and holds the note down behind it",
		New:   func() Block { return linked(&compressor{}) },
		Parameters: []Parameter{
			{Name: "threshold", Title: "Threshold", Unit: "dB", Min: -50, Max: -10, Default: -42},
			{Name: "ratio", Title: "Ratio", Min: 1, Max: 20, Default: 8, Log: true},
			{Name: "knee", Title: "Knee", Unit: "dB", Min: 0, Max: 60, Default: 3},
			{Name: "attack", Title: "Attack", Unit: "ms", Min: 1, Max: 500, Default: 45, Log: true},
			{Name: "release", Title: "Release", Unit: "ms", Min: 10, Max: 5000, Default: 200, Log: true},
			{Name: "low-cut", Title: "Detector low cut", Unit: "Hz", Min: 150, Max: 4000, Default: 400, Log: true},
			{Name: "makeup", Title: "Makeup", Unit: "dB", Min: 0, Max: 36, Default: 13.5},
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// compressor turns down what rises above the threshold, by the ratio. It
// feeds forward and hears the peak of each frame, less its lows if those
// should not pump the rest. It is clean, and slow enough to let the pick through,
// which stands out over the held note as a knock and stops at a roof. The knee
// begins at the threshold. A pick over strings that still ring opens it again, and
// presses them deeper until the release has passed, unless the picks come fast, whose
// notes would have no body left. The mix blends in the sound
// uncompressed.
type compressor struct {
	low                             [2]signal.StateVariable
	frequency                       glide
	cut                             detector
	threshold, slope, makeup, blend ease
	blends                          [MaxFrames]float32
	pump                            pump
	player                          player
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
		cut := c.cut.next(overshoot(over-knobs[2]/2, c.slope.next(1-1/knobs[1]), knobs[2]), attack, release)
		open, pressed := c.pump.next(left[i], right[i], attack, release)
		cut = (cut + 8*pressed*c.pump.slow) * (1 - open)
		gains[i] = fromDecibels(-cut) * c.makeup.next(makeup)
		c.blends[i] = c.blend.next(knobs[7]/100) * c.player.next(left[i], right[i])
	}
}

func (c *compressor) voice(_ int, samples, gains, _ []float32) {
	for i, dry := range samples {
		samples[i] = blend(dry, roof(dry*gains[i]), c.blends[i])
	}
}
