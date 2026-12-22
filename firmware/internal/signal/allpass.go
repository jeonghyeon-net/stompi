package signal

import "math"

// Allpass is an allpass filter of first order in the topology-preserving
// form, which passes every frequency at the same level and shifts its phase
// from 0 at 0 Hz through -90° at its frequency to -180°. It stays stable while
// its frequency moves at audio rate, as in a phaser, and a chain of them may
// share one Gain.
type Allpass struct{ s float32 }

// AllpassGain returns the gain that tunes an Allpass to hz.
func AllpassGain(hz float32) float32 {
	g := Tan(math.Pi * min(hz, Rate*0.49) / Rate)
	return g / (1 + g)
}

// Process filters a frame with the gain of AllpassGain.
func (a *Allpass) Process(x, gain float32) float32 {
	v := gain * (x - a.s)
	low := v + a.s
	a.s = low + v
	return 2*low - x
}

func (a *Allpass) Reset() { a.s = 0 }
