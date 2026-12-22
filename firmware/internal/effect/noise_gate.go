package effect

func init() {
	register(&Kind{Name: "noise-gate", Title: "Noise Gate", Group: "dynamics",
		About: "Silence between the notes",
		New:   func() Block { return linked(&gate{}) },
		Params: []Param{
			{Name: "threshold", Title: "Threshold", Unit: "dB", Min: -70, Max: 0, Default: -34},
			{Name: "hysteresis", Title: "Hysteresis", Unit: "dB", Min: 0, Max: 24, Default: 4},
			{Name: "attack", Title: "Attack", Unit: "ms", Min: 0.1, Max: 200, Default: 1, Log: true},
			{Name: "hold", Title: "Hold", Unit: "ms", Min: 0, Max: 500, Default: 20},
			{Name: "release", Title: "Release", Unit: "ms", Min: 5, Max: 2000, Default: 60, Log: true},
			{Name: "range", Title: "Range", Unit: "dB", Min: -60, Max: 0, Default: -60},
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

func (g *gate) gains(out, l, r, p []float32) {
	open := fromDecibels(2 * p[0])
	shut := open * fromDecibels(-2*p[1])
	attack, release := pace(p[2]), pace(p[4])
	hold := int(p[3] / 1000 * Rate)
	const detect = 1.0 / (0.005 * Rate)
	if g.gain == 0 {
		g.level, g.gain = p[5], fromDecibels(p[5])
	}
	for i := range out {
		v := louder(l[i], r[i])
		g.power += detect * (v*v - g.power)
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
			g.gain = fromDecibels(g.level)
		}
		out[i] = g.gain
	}
}
