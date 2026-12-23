package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "chainsaw", Title: "Chainsaw", Group: "drive",
		About: "The buzzing wall of death metal",
		New:   newChainsaw,
		Parameters: driveParameters(percentKnob("gain", "Gain", 0, 70), percentKnob("low", "Low", 0, 80), percentKnob("high", "High", 0, 80),
			percentKnob("buzz", "Buzz", 0, 53))})
}

// chainsaw is the buzz-saw of Swedish death metal: far too much gain into
// hard clipping, and then gyrators, a hump at 100 Hz and sharp peaks at 960 Hz
// and 1.3 kHz, that are meant to be turned all the way up. Buzz is the fizz
// above them.
type chainsaw struct {
	drive
	coupling, between, dull signal.OnePole
	low, high, higher, fizz section
	gain                    signal.Smooth
	first                   uneven
	last                    signal.Clip
}

func newChainsaw() Block {
	return &chainsaw{coupling: pole(150, 1), between: pole(100, 4), dull: pole(5000, 4)}
}

func (c *chainsaw) Process(samples, knobs []float32, _ *Context) {
	c.low.aim(signal.Bell, 90, 1, 0.36*knobs[1]-16)
	c.high.aim(signal.Bell, 960, 2, 0.24*knobs[2]-7)
	c.higher.aim(signal.Bell, 1300, 2, 0.24*knobs[2]-7)
	c.fizz.aim(signal.LowPass, turned(knobs[3], 1500, 7600), 1, 0)
	c.part(samples, knobs)
	c.coupling.HighPass(samples)
	c.gain.Scale(samples, turned(knobs[0], 4, 100))
	values := c.up(samples)
	c.first.process(values, 0.5)
	c.between.HighPass(values)
	c.dull.LowPass(values)
	for i := range values {
		values[i] *= 8
	}
	c.last.Process(values)
	c.down(samples, values)
	filtered(samples, &c.low, &c.high, &c.higher, &c.fizz)
	c.join(samples, knobs, -30.8-0.22*max(knobs[2]-80, 0))
}
