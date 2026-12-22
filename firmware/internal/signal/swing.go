package signal

// Modes are sixteen swings, each kept as its last two frames. A frame of one
// is Turn times the last, Fall times the one before, and Gain times what
// strikes it.
type Modes struct {
	now, was         [16]float32
	Turn, Fall, Gain [16]float32
}

// Swing strikes modes and adds what is heard of them, apart for each four that
// follow each other, frame by frame.
func Swing(modes []Modes, heard [][4]float32, struck []float32) {
	heard = heard[:len(struck)]
	pairs := len(struck) / 2
	if pairs > 0 {
		swing(&heard[0], &struck[0], pairs, &modes[0], len(modes))
	}
	swingPlain(modes, heard[2*pairs:], struck[2*pairs:])
}

func swingPlain(modes []Modes, heard [][4]float32, struck []float32) {
	for i := range modes {
		m := &modes[i]
		for frame, x := range struck {
			for j, now := range m.now {
				m.now[j], m.was[j] = x*m.Gain[j]+m.Turn[j]*now+m.Fall[j]*m.was[j], now
				heard[frame][j&3] += m.now[j]
			}
		}
	}
}

// swing is in swing_arm64.s.
//
//go:noescape
func swing(heard *[4]float32, struck *float32, pairs int, modes *Modes, count int)
