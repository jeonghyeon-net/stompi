package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/dsp"
)

func init() {
	register(&Kind{Name: "gate", Title: "Noise Gate", Group: "dynamics", New: func() Block { return &gate{} },
		Params: []Param{
			{Name: "threshold", Title: "Threshold", Unit: "dB", Min: -96, Max: 0, Default: -60},
			{Name: "hysteresis", Title: "Hysteresis", Unit: "dB", Min: 0, Max: 12, Default: 6},
			{Name: "attack", Title: "Attack", Unit: "ms", Min: 0.1, Max: 20, Default: 1, Log: true},
			{Name: "hold", Title: "Hold", Unit: "ms", Min: 0, Max: 500, Default: 20},
			{Name: "release", Title: "Release", Unit: "ms", Min: 5, Max: 2000, Default: 150, Log: true},
			{Name: "range", Title: "Range", Unit: "dB", Min: -96, Max: 0, Default: -80},
		}})
}

// gate silences the sound between notes. It opens when the level of the
// last 5 ms rises above the threshold, and closes once it has stayed below
// the threshold less the hysteresis for the hold, which keeps it from
// chattering on a note that dies. Its gain moves in dB, as a sound fades.
type gate struct {
	power float32 // the mean of the square, over about 5 ms
	open  bool
	held  int // frames below the threshold
	gain  float32
	level float32 // gain in dB
}

func (g *gate) Process(x, p []float32, _ *Context) {
	open := float32(math.Pow(10, float64(p[0])/10))
	shut := open * float32(math.Pow(10, -float64(p[1])/10))
	attack := 1 - float32(math.Exp(-1/float64(p[2]/1000*Rate)))
	release := 1 - float32(math.Exp(-1/float64(p[4]/1000*Rate)))
	hold := int(p[3] / 1000 * Rate)
	const detect = 1.0 / (0.005 * Rate)
	if g.gain == 0 {
		g.level, g.gain = p[5], dsp.DB(p[5])
	}
	for i := range x {
		g.power += detect * (x[i]*x[i] - g.power)
		switch {
		case g.power > open:
			g.open, g.held = true, 0
		case g.open && g.power < shut:
			g.held++
			if g.held > hold {
				g.open = false
			}
		case g.open:
			g.held = 0
		}
		target, rate := p[5], release
		if g.open {
			target, rate = 0, attack
		}
		if d := target - g.level; d > 1e-3 || d < -1e-3 {
			g.level += rate * d
			g.gain = dsp.DB(g.level)
		}
		x[i] *= g.gain
	}
}
