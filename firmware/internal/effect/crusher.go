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
			{Name: "bits", Title: "Bits", Min: 1, Max: 6, Default: 2.5},
			{Name: "rate", Title: "Sample rate", Unit: "Hz", Min: 300, Max: 24000, Default: 3000, Log: true},
			percentKnob("jitter", "Jitter", 0, 0),
			{Name: "filter", Title: "Filter", Unit: "Hz", Min: 300, Max: 16000, Default: 8000, Log: true},
			percentKnob("mix", "Mix", 0, 100),
			levelParameter,
		}})
}

// crusher is an early sampler: it holds each frame until its own slow clock
// comes round and rounds it to few steps, and what folds back is the sound it is for.
// The steps shrink half as fast as the note, so that it falls to pieces as it dies, down
// to a square of the last step, but does not fall between them.
// Jitter makes the clock stumble, and the filter takes the edges off.
type crusher struct {
	held, clock, jitter float32
	size, now           signal.Envelope
	seed                uint32
	filter              section
	crushed             [MaxFrames]float32
	mix, level          signal.Smooth
}

func newCrusher() Block {
	crusher := &crusher{seed: 1, jitter: 1}
	crusher.size.Times(0.001, 0.15)
	crusher.now.Times(0.001, 0.012)
	return crusher
}

func (c *crusher) Process(samples, knobs []float32, _ *Context) {
	c.filter.aim(signal.LowPass, knobs[3], 0.9, 0)
	steps := signal.Exp2(knobs[0] - 1)
	level, trim := signal.Gain(knobs[5]), signal.Gain(1.6-3.2*max(2.5-knobs[0], 0)) // few steps are loud
	crushed := c.crushed[:len(samples)]
	for i, v := range samples {
		size, now := c.size.Next(v), c.now.Next(v)
		c.clock += knobs[1] / Rate * c.jitter
		if c.clock >= 1 {
			c.clock -= 1
			// silent for hiss, and as soon as the string is damped
			quiet := min(now/0.002, 1)
			ringing := min(max(now/(size+1e-6)-0.08, 0)/0.27, 1)
			// as large as the note at its loudest, more and more so as it dies
			size := 0.5*float32(math.Sqrt(float64(size))) + 0.0001
			v := min(max(v/size, -1.25), 1.25)
			c.held = (float32(math.Floor(float64(v*steps))) + 0.5) / steps * size * quiet * quiet * ringing
			c.seed = c.seed*1664525 + 1013904223
			c.jitter = signal.Exp2(knobs[2] / 100 * (float32(c.seed>>16)/65536 - 0.8) * 6)
		}
		crushed[i] = c.held
	}
	filtered(crushed, &c.filter)
	for i, v := range samples {
		samples[i] = blend(v, trim*crushed[i], c.mix.Next(knobs[4]/100)) * c.level.Next(level)
	}
}
