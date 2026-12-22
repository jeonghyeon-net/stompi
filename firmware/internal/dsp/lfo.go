package dsp

import "math"

// LFO is a slow oscillator for modulation. Its phase runs from 0 to 1.
type LFO struct{ Phase float32 }

// Next moves one frame on at hz and returns the phase.
func (l *LFO) Next(hz float32) float32 {
	l.Phase += hz / Rate
	if l.Phase >= 1 {
		l.Phase -= 1
	}
	return l.Phase
}

// Sine returns the sine of a phase, between -1 and 1, to 0.1%.
func Sine(phase float32) float32 {
	x := phase - float32(math.Floor(float64(phase)))
	// a parabola for each half, made rounder
	if x < 0.5 {
		y := 8*x - 16*x*x
		return 0.775*y + 0.225*y*y
	}
	x -= 0.5
	y := 8*x - 16*x*x
	return -(0.775*y + 0.225*y*y)
}

// Triangle returns a triangle of a phase, between -1 and 1.
func Triangle(phase float32) float32 {
	x := phase - float32(math.Floor(float64(phase)))
	if x < 0.5 {
		return 4*x - 1
	}
	return 3 - 4*x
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
func (e *Envelope) Next(x float32) float32 {
	// a wave goes up and down too often for a branch to be guessed
	way := max(x, -x) - e.Level
	e.Level += e.attack*max(way, 0) + e.decay*min(way, 0)
	return e.Level
}
