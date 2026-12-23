package effect

func init() {
	register(&Kind{Name: "noise-gate", Title: "Noise Gate", Group: "dynamics",
		About: "Silence between the notes",
		New:   func() Block { return linked(&noiseGate{player: player{alert: 5}}) },
		Parameters: []Parameter{
			{Name: "threshold", Title: "Threshold", Unit: "dB", Min: -70, Max: -20, Default: -45},
			{Name: "hysteresis", Title: "Hysteresis", Unit: "dB", Min: 0, Max: 24, Default: 4},
			{Name: "attack", Title: "Attack", Unit: "ms", Min: 0.1, Max: 200, Default: 0.3, Log: true},
			{Name: "hold", Title: "Hold", Unit: "ms", Min: 0, Max: 500, Default: 50},
			{Name: "release", Title: "Release", Unit: "ms", Min: 5, Max: 2000, Default: 200, Log: true},
			{Name: "range", Title: "Range", Unit: "dB", Min: 0, Max: 60, Default: 60},
		}})
}

// noiseGate silences the sound between notes. It opens when the level of the
// last 5 ms rises above the threshold, or at once when a pick goes far above
// it, and closes once it has stayed below the threshold less the hysteresis for
// the hold, which keeps it from chattering on a note that dies. When the strings are
// damped it shuts out up to 10 dB more, as the hiss of a drive is louder than the end of
// a clean note. Its gain moves in dB, as a sound fades.
type noiseGate struct {
	power  float32 // the mean of the square, over about 5 ms
	open   bool
	held   int // frames below the threshold
	gain   float32
	level  float32 // gain in dB
	player player
}

func (g *noiseGate) gains(out, left, right, knobs []float32) {
	open := fromDecibels(2 * knobs[0])
	shut := open * fromDecibels(-2*knobs[1])
	attack, release := pace(knobs[2]), pace(knobs[4])
	hold := int(knobs[3] / 1000 * Rate)
	const detect, pick = 1.0 / (0.005 * Rate), 10
	if g.gain == 0 {
		g.level, g.gain = -knobs[5], fromDecibels(-knobs[5])
	}
	for i := range out {
		v := louder(left[i], right[i])
		g.power += detect * (v*v - g.power)
		g.player.next(left[i], right[i])
		open, shut := open, shut
		if g.player.resting {
			open, shut = 10*open, 10*shut
		}
		switch {
		case g.power > open || v*v > pick*open:
			g.open, g.held = true, 0
		case g.open && g.power < shut:
			g.held++
			if g.held > hold {
				g.open = false
			}
		case g.open:
			g.held = 0
		}
		target, rate := -knobs[5], release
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
