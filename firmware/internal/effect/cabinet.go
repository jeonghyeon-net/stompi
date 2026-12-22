package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/dsp"
)

// taps is the longest impulse response a cabinet plays, about 341 ms.
const taps = 16384

func init() {
	register(&Kind{Name: "cabinet", Title: "IR", Group: "cabinet",
		About: "A real cabinet captured as an impulse response, from TONE3000",
		Files: "impulses",
		New:   func() Block { return &cabinet{} },
		Params: []Param{
			{Name: "level", Title: "Level", Unit: "dB", Min: -24, Max: 12, Default: 0},
			{Name: "low", Title: "Low cut", Unit: "Hz", Min: 20, Max: 500, Default: 20, Log: true},
			{Name: "high", Title: "High cut", Unit: "Hz", Min: 2000, Max: 20000, Default: 20000, Log: true},
			{Name: "mix", Title: "Mix", Unit: "%", Min: 0, Max: 100, Default: 100},
		}})
}

// cabinet plays the sound through the impulse response of a speaker cabinet
// and a microphone. The responses are made as loud as each other on load.
type cabinet struct {
	convolver       *dsp.Convolver
	started         bool
	gain, mix       dsp.Smooth
	low, high       dsp.Smooth // log2 of Hz
	lowCut, highCut dsp.SVF
	dry             [MaxFrames]float32
}

func (c *cabinet) Load(_ string, data []byte) error {
	h, err := dsp.Impulse(data, taps)
	if err != nil {
		return err
	}
	c.convolver = dsp.NewConvolver(h, Frames)
	return nil
}

func (c *cabinet) Process(x, p []float32, _ *Context) {
	if c.convolver == nil {
		return
	}
	gain, mix := dsp.DB(p[0]), p[3]/100
	low, high := float32(math.Log2(float64(p[1]))), float32(math.Log2(float64(p[2])))
	if !c.started {
		c.started = true
		c.gain.Value, c.mix.Value, c.low.Value, c.high.Value = gain, mix, low, high
	}
	c.lowCut.Tune(float32(math.Exp2(float64(c.low.Value))), math.Sqrt2/2)
	c.highCut.Tune(float32(math.Exp2(float64(c.high.Value))), math.Sqrt2/2)
	dry := c.dry[:len(x)]
	copy(dry, x)
	c.convolver.Process(x)
	for i, v := range x {
		_, _, v = c.lowCut.Process(v)
		v, _, _ = c.highCut.Process(v)
		m := c.mix.Next(mix)
		x[i] = c.gain.Next(gain) * (dry[i] + m*(v-dry[i]))
		c.low.Next(low)
		c.high.Next(high)
	}
}
