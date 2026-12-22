package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "crusher", Title: "Bit Crusher", Group: "drive",
		About: "Fewer bits and a slower clock, from grain to ruin",
		New:   func() Block { return newCrusher() },
		Parameters: []Parameter{
			{Name: "bits", Title: "Bits", Min: 1, Max: 5, Default: 3},
			{Name: "rate", Title: "Sample rate", Unit: "Hz", Min: 300, Max: 24000, Default: 6000, Log: true},
			percentKnob("jitter", "Jitter", 0, 0),
			{Name: "filter", Title: "Filter", Unit: "Hz", Min: 300, Max: 16000, Default: 5000, Log: true},
			percentKnob("mix", "Mix", 0, 100),
			levelParameter,
		}})
}

// crusher is an early sampler: it holds each frame until its own slow clock
// comes round and rounds it to few steps, and what folds back is the sound it is for.
// The steps shrink with the note, so that its end does not fall between them.
// Jitter makes the clock stumble, and the filter takes the edges off.
type crusher struct {
	held, clock, jitter float32
	size                signal.Envelope
	seed                uint32
	filter              section
	crushed             [MaxFrames]float32
	mix, level          signal.Smooth
}

func newCrusher() Block {
	crusher := &crusher{seed: 1, jitter: 1}
	crusher.size.Times(0.001, 0.1)
	return crusher
}

func (c *crusher) Process(samples, knobs []float32, _ *Context) {
	c.filter.aim(signal.LowPass, knobs[3], 0.9, 0)
	steps := signal.Exp2(knobs[0] - 1)
	level := signal.Gain(knobs[5])
	crushed := c.crushed[:len(samples)]
	for i, v := range samples {
		size := c.size.Next(v)
		c.clock += knobs[1] / Rate * c.jitter
		if c.clock >= 1 {
			c.clock -= 1
			size := 1.6 * max(size, 0.003)
			c.held = float32(math.Floor(float64(v/size*steps+0.5))) / steps * size
			c.seed = c.seed*1664525 + 1013904223
			c.jitter = signal.Exp2(knobs[2] / 100 * (float32(c.seed>>16)/32768 - 1) * 2)
		}
		crushed[i] = c.held
	}
	filtered(crushed, &c.filter)
	for i, v := range samples {
		samples[i] = blend(v, crushed[i], c.mix.Next(knobs[4]/100)) * c.level.Next(level)
	}
}
