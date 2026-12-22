package signal

import "math"

// Allpass is an allpass filter of first order in the topology-preserving
// form, which passes every frequency at the same level and shifts its phase
// from 0 at 0 Hz through -90° at its frequency to -180°. It stays stable while
// its frequency moves at audio rate, as in a phaser, and a chain of them may
// share one Gain.
type Allpass struct{ state float32 }

// AllpassGain returns the gain that tunes an Allpass to a frequency.
func AllpassGain(frequency float32) float32 {
	g := Tan(math.Pi * min(frequency, Rate*0.49) / Rate)
	return g / (1 + g)
}

// Process filters a frame with the gain of AllpassGain.
func (a *Allpass) Process(sample, gain float32) float32 {
	v := gain * (sample - a.state)
	low := v + a.state
	a.state = low + v
	return 2*low - sample
}

func (a *Allpass) Reset() { a.state = 0 }
