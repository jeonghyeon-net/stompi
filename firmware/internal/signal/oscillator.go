package signal

import "math"

// Oscillator is a slow oscillator for modulation. Its phase runs from 0 to 1.
type Oscillator struct{ Phase float32 }

// Next moves one frame on at a frequency and returns the phase.
func (l *Oscillator) Next(frequency float32) float32 {
	l.Phase += frequency / Rate
	if l.Phase >= 1 {
		l.Phase -= 1
	}
	return l.Phase
}

// Sine returns the sine of a phase, between -1 and 1, to 0.1%.
func Sine(phase float32) float32 {
	part := phase - float32(math.Floor(float64(phase)))
	// a parabola for each half, made rounder
	if part < 0.5 {
		y := 8*part - 16*part*part
		return 0.775*y + 0.225*y*y
	}
	part -= 0.5
	y := 8*part - 16*part*part
	return -(0.775*y + 0.225*y*y)
}

// Triangle returns a triangle of a phase, between -1 and 1.
func Triangle(phase float32) float32 {
	part := phase - float32(math.Floor(float64(phase)))
	if part < 0.5 {
		return 4*part - 1
	}
	return 3 - 4*part
}

// Envelope follows the level of a sound, rising and falling in given times.
type Envelope struct {
	Level         float32
	attack, decay float32
}

// Times sets how long the level takes to rise and to fall by 63%.
func (e *Envelope) Times(attack, release float32) {
	e.attack = 1 - float32(math.Exp(-1/float64(max(attack, 1e-5)*Rate)))
	e.decay = 1 - float32(math.Exp(-1/float64(max(release, 1e-5)*Rate)))
}

// Next follows one frame on.
func (e *Envelope) Next(sample float32) float32 {
	way := max(sample, -sample) - e.Level
	if way > 0 {
		e.Level += e.attack * way
	} else {
		e.Level += e.decay * way
	}
	return e.Level
}
