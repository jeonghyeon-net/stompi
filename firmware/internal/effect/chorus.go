package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/dsp"

func init() {
	register(&Kind{Name: "chorus", Title: "Chorus", Group: "modulation",
		New: func() Block { return newChorus() },
		Params: []Param{
			sweepRate(0.05, 10, 0.8),
			sweepSync,
			percentKnob("depth", "Depth", 0, 50),
			{Name: "delay", Title: "Delay", Unit: "ms", Min: 2, Max: 30, Default: 8, Log: true},
			{Name: "tone", Title: "Tone", Unit: "Hz", Min: 2000, Max: 20000, Default: 8000, Log: true},
			{Name: "feedback", Title: "Feedback", Unit: "%", Min: -50, Max: 50},
			percentKnob("mix", "Mix", 0, 50),
		}})
}

// voices are the delays of the three voices of the chorus against the delay
// knob. Their LFOs are a third of a turn apart, so that the sum stays thick
// while each of them bends the pitch.
var voices = [...]float32{1, 1.27, 0.79}

// chorus mixes the sound with three copies of it, each a little late by a
// time that an LFO sweeps, so that each is a little sharp or flat in turn:
// J. Dattorro, "Effect Design Part 2: Delay-Line Modulation and Chorus",
// Journal of the Audio Engineering Society, 1997. A low pass on the copies takes the edge off, as in a chorus
// with a bucket brigade.
type chorus struct {
	lfo                        lfo
	line                       *dsp.Delay
	depth, tone, feedback, wet dsp.Smooth
	delay                      float32 // in frames, gliding slowly
	low                        dsp.OnePole
	block                      dsp.DCBlocker
}

func newChorus() *chorus {
	return &chorus{lfo: newLFO(0.8), line: dsp.NewDelay(Rate * 45 / 1000),
		depth: dsp.Smooth{Value: 0.5}, tone: dsp.Smooth{Value: 8000}, wet: dsp.Smooth{Value: 0.5},
		delay: 8 * Rate / 1000}
}

func (c *chorus) Process(x, p []float32, ctx *Context) {
	hz := sweepTarget(p[0], p[1], ctx)
	delay := p[3] * Rate / 1000
	for i := range x {
		phase := c.lfo.next(hz)
		// a glide of about 100 ms bends the pitch smoothly when the delay is turned
		c.delay += 0.0002 * (delay - c.delay)
		swing := c.depth.Next(p[2]/100) * min(0.003*Rate, 0.56*c.delay)
		var wet float32
		for v, k := range voices {
			wet += c.line.Read(c.delay*k + swing*dsp.Sine(phase+float32(v)/3) - 1)
		}
		c.low.Tune(c.tone.Next(p[4]))
		wet, _ = c.low.Process(wet * (1.0 / 3))
		c.line.Write(x[i] + c.feedback.Next(p[5]/100)*dsp.Tanh(c.block.Process(wet)))
		// equal power, since the copies are as much unlike the sound as like it
		m := c.wet.Next(p[6]/100) * 0.25
		x[i] = x[i]*dsp.Sine(m+0.25) + wet*dsp.Sine(m)
	}
}
