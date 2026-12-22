package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "chorus", Title: "Chorus", Group: "modulation",
		About: "Shimmer and width, from slight to seasick",
		New:   func() Block { return wide(newChorus()) },
		Params: []Param{
			sweepRate(0.05, 10, 0.7),
			sweepSync,
			percentKnob("depth", "Depth", 0, 75),
			{Name: "delay", Title: "Delay", Unit: "ms", Min: 1, Max: 30, Default: 3.5, Log: true},
			toneKnob(7000),
			lowCutKnob(100),
			{Name: "feedback", Title: "Feedback", Unit: "%", Min: -80, Max: 80, Default: 45},
			spreadKnob(50),
			percentKnob("mix", "Mix", 0, 70),
		}})
}

// chorus mixes the sound with two copies of it on each side, a little late by
// times that an LFO sweeps against each other, so that one is sharp while the
// other is flat: J. Dattorro, "Effect Design Part 2: Delay-Line Modulation
// and Chorus", Journal of the Audio Engineering Society, 1997.
type chorus struct {
	lfo   lfo
	knobs eased
	delay creep // in frames
	sides [2]struct {
		line  *signal.Delay
		at    [2]slide
		near  slide
		tint  tint
		block signal.OffsetBlocker
		fb    slide
		mix   mixer
	}
}

func newChorus() *chorus {
	c := &chorus{lfo: newLFO(0.7)}
	for s := range c.sides {
		c.sides[s].line = signal.NewDelay(Rate * 95 / 1000)
	}
	return c
}

func (c *chorus) ProcessStereo(l, r, p []float32, ctx *Context) {
	hz := sweepTarget(p[0], p[1], ctx)
	for len(l) > 0 {
		n := min(len(l), span)
		phase, k := c.lfo.span(hz, n), c.knobs.span(p)
		delay := c.delay.span(p[3] * Rate / 1000)
		// no more than a good semitone each way, however fast
		swing := k[2] / 100 * min(0.0045*Rate, 0.012*Rate/c.lfo.hz.Value, 0.8*delay)
		dry, wet := equal(k[8] / 100)
		for s, x := range [2][]float32{l[:n], r[:n]} {
			side := &c.sides[s]
			delay := delay * (1 + float32(s)*k[7]/100)
			turn := swing * signal.Sine(phase+float32(s)*k[7]/200)
			side.near.to(1.25+0.6*k[2]/100*signal.Sine(phase+0.25+float32(s)*k[7]/200), n)
			side.at[0].to(delay+turn, n)
			side.at[1].to(1.45*delay-turn, n)
			side.tint.tune(k[5], k[4])
			side.fb.to(k[6]/200, n) // the voices add up to twice the sound
			side.mix.to(dry, wet, n)
			for i, v := range x {
				y := side.tint.process(side.line.Read(side.at[0].next()) + 0.8*side.line.Read(side.at[1].next()))
				side.line.Write(v + side.fb.next()*signal.Tanh(side.block.Process(y)))
				x[i] = side.mix.next(v, y*side.near.next())
			}
		}
		l, r = l[n:], r[n:]
	}
}
