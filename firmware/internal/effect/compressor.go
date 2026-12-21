package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/dsp"
)

func init() {
	register(&Kind{Name: "compressor", Title: "Compressor", Group: "dynamics", New: func() Block { return &compressor{} },
		Params: []Param{
			{Name: "threshold", Title: "Threshold", Unit: "dB", Min: -60, Max: 0, Default: -24},
			{Name: "ratio", Title: "Ratio", Min: 1, Max: 20, Default: 4, Log: true},
			{Name: "knee", Title: "Knee", Unit: "dB", Min: 0, Max: 24, Default: 6},
			{Name: "attack", Title: "Attack", Unit: "ms", Min: 0.1, Max: 100, Default: 10, Log: true},
			{Name: "release", Title: "Release", Unit: "ms", Min: 10, Max: 2000, Default: 150, Log: true},
			{Name: "makeup", Title: "Makeup", Unit: "dB", Min: 0, Max: 30, Default: 6},
			{Name: "mix", Title: "Mix", Unit: "%", Min: 0, Max: 100, Default: 100},
		}})
}

// compressor turns down what rises above the threshold, by the ratio, after
// Giannoulis, Massberg and Reiss, "Digital dynamic range compressor design:
// a tutorial and analysis" (Journal of the AES, 2012): it feeds forward, finds the gain in
// dB from the peak of each frame with a soft knee, and smooths the reduction
// with a peak detector whose attack and release are apart. The mix blends in
// the sound uncompressed, as for a bass.
type compressor struct {
	held, cut float32 // the reduction in dB, held and then smoothed
	makeup    dsp.Smooth
	mix       dsp.Smooth
	ready     bool
}

func (c *compressor) Process(x, p []float32, _ *Context) {
	threshold, ratio, knee := p[0], p[1], p[2]
	attack := float32(math.Exp(-1 / float64(p[3]/1000*Rate)))
	release := float32(math.Exp(-1 / float64(p[4]/1000*Rate)))
	makeup, mix := dsp.DB(p[5]), p[6]/100
	if !c.ready {
		c.makeup.Value, c.mix.Value, c.ready = makeup, mix, true
	}
	slope := 1/ratio - 1
	for i := range x {
		level := float32(20 * math.Log10(max(math.Abs(float64(x[i])), 1e-6)))
		over := level - threshold
		var cut float32
		switch {
		case 2*over >= knee:
			cut = -slope * over
		case 2*over > -knee:
			o := over + knee/2
			cut = -slope * o * o / (2 * knee)
		}
		c.held = max(cut, release*c.held+(1-release)*cut)
		c.cut = attack*c.cut + (1-attack)*c.held
		g := float32(math.Pow(10, float64(-c.cut)/20)) * c.makeup.Next(makeup)
		m := c.mix.Next(mix)
		x[i] *= 1 - m + m*g
	}
}
