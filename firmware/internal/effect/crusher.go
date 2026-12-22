package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "crusher", Title: "Bit Crusher", Group: "drive",
		About: "Fewer bits and a slower clock, from grain to ruin",
		New:   func() Block { return &crusher{seed: 1, jitter: 1} },
		Params: []Param{
			{Name: "bits", Title: "Bits", Min: 1, Max: 8, Default: 4},
			{Name: "rate", Title: "Sample rate", Unit: "Hz", Min: 300, Max: 24000, Default: 5000, Log: true},
			percentKnob("jitter", "Jitter", 0, 0),
			{Name: "filter", Title: "Filter", Unit: "Hz", Min: 300, Max: 16000, Default: 9000, Log: true},
			percentKnob("mix", "Mix", 0, 100),
			levelParam,
		}})
}

// crusher is an early sampler: it holds each frame until its own slow clock
// comes round and rounds it to few steps, and what folds back is the sound it is for.
// Jitter makes the clock stumble, and the filter takes the edges off.
type crusher struct {
	held, clock, jitter float32
	seed                uint32
	filter              section
	crushed             [MaxFrames]float32
	mix, level          signal.Smooth
}

func (c *crusher) Process(x, p []float32, _ *Context) {
	c.filter.aim(signal.LowPass, p[3], 0.9, 0)
	steps := signal.Exp2(p[0] - 1)
	level := signal.Gain(p[5])
	crushed := c.crushed[:len(x)]
	for i, v := range x {
		c.clock += p[1] / Rate * c.jitter
		if c.clock >= 1 {
			c.clock -= 1
			c.held = float32(math.Floor(float64(2*v*steps+0.5))) / steps / 2
			c.seed = c.seed*1664525 + 1013904223
			c.jitter = signal.Exp2(p[2] / 100 * (float32(c.seed>>16)/32768 - 1) * 2)
		}
		crushed[i] = c.held
	}
	filtered(crushed, &c.filter)
	for i, v := range x {
		x[i] = blend(v, crushed[i], c.mix.Next(p[4]/100)) * c.level.Next(level)
	}
}
