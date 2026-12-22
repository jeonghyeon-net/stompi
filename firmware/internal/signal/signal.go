// Package signal has the pieces that the blocks of sound are made of. Nothing in
// it allocates once made, so all of it may run in the audio loop.
package signal

import "math"

// Gain returns the gain of a level in decibels.
func Gain(decibels float32) float32 { return Exp2(decibels * (math.Log2E * math.Ln10 / 20)) }

// Smooth moves a value towards its target in about 10 ms at 48 kHz, so that
// turning a knob does not click.
type Smooth struct{ Value float32 }

// Next moves one frame on.
func (s *Smooth) Next(target float32) float32 {
	s.Value += 0.002 * (target - s.Value)
	return s.Value
}

// Tanh is a smooth clipper, close to math.Tanh and much cheaper.
func Tanh(x float32) float32 {
	if x > 4.97 {
		return 1
	}
	if x < -4.97 {
		return -1
	}
	x2 := x * x
	return x * (135135 + x2*(17325+x2*(378+x2))) / (135135 + x2*(62370+x2*(3150+x2*28)))
}
