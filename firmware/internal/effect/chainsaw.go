package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "chainsaw", Title: "Chainsaw", Group: "drive",
		About: "The buzzing wall of death metal",
		New:   newChainsaw,
		Params: driveParams(percentKnob("gain", "Gain", 0, 85), percentKnob("low", "Low", 0, 80), percentKnob("high", "High", 0, 80),
			percentKnob("buzz", "Buzz", 0, 50))})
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

func (c *chainsaw) Process(x, p []float32, _ *Context) {
	c.low.aim(signal.Bell, 100, 0.7, 0.36*p[1]-16)
	c.high.aim(signal.Bell, 960, 1.8, 0.28*p[2]-8)
	c.higher.aim(signal.Bell, 1300, 1.8, 0.28*p[2]-8)
	c.fizz.aim(signal.LowPass, turned(p[3], 1500, 13000), 1, 0)
	c.part(x, p)
	c.coupling.HighPass(x)
	c.gain.Scale(x, turned(p[0], 1, 100))
	v := c.up(x)
	c.first.process(v, 0.5)
	c.between.HighPass(v)
	c.dull.LowPass(v)
	for i := range v {
		v[i] *= 8
	}
	c.last.Process(v)
	c.down(x, v)
	filtered(x, &c.low, &c.high, &c.higher, &c.fizz)
	c.join(x, p, -40)
}
