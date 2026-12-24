package signal

import (
	"math"
	"math/cmplx"
)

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

// Steps lets a wave with jumps and bends, whose exact moments must be known,
// through the analog filter that would stand before a converter: flat to 17 kHz
// and 80 dB down from 36 kHz. Between them the wave is straight, so the
// filter's answer is known without a table of it. It is StepsLate frames late, as any filter.
type Steps struct {
	rings [3]complex64
	left  int // frames until nothing of them is heard
}

// StepsLate is how many frames the filter of Steps takes.
const StepsLate = 1.793912

const stepParts = 256 // places between two frames for which the rings are known

var (
	// an elliptic filter of sixth order: its poles, by frames, and what a jump and a bend leave in them
	stepPoles   = [3]complex128{-1.00896315 + 0.690015529i, -0.665226929 + 1.79383568i, -0.220063026 + 2.33985633i}
	stepParcels = [3]complex128{0.35429781 - 1.32519541i, -0.60563766 + 0.54901547i, 0.25114821 - 0.04217048i}

	jumpRings, bendRings, stepTurns = ringing()
)

func ringing() (jumps, bends [stepParts + 1][3]complex64, turns [3]complex64) {
	for k, pole := range stepPoles {
		turns[k] = complex64(cmplx.Exp(pole))
		for part := range jumps {
			ring := 2 * stepParcels[k] / pole * cmplx.Exp(pole*complex(float64(part)/stepParts, 0))
			jumps[part][k], bends[part][k] = complex64(ring), complex64(ring/pole)
		}
	}
	return jumps, bends, turns
}

// Add tells of a jump, and of a bend as how much more the wave changes in a
// frame from here on, that happened a part of a frame before the next one.
func (s *Steps) Add(ago, jump, bend float32) {
	place := min(max(ago, 0), 1) * stepParts
	part := min(int(place), stepParts-1)
	far := place - float32(part)
	jumpFar, bendFar := complex(jump*far, 0), complex(bend*far, 0)
	jumpNear, bendNear := complex(jump, 0)-jumpFar, complex(bend, 0)-bendFar
	s.left = 96
	for k := range s.rings {
		s.rings[k] += jumpNear*jumpRings[part][k] + jumpFar*jumpRings[part+1][k] + bendNear*bendRings[part][k] + bendFar*bendRings[part+1][k]
	}
}

// Next takes a frame of the wave as it is, and how much it changes in a frame there.
func (s *Steps) Next(plain, slope float32) float32 {
	frame := plain - slope*StepsLate
	if s.left == 0 {
		return frame
	}
	if s.left--; s.left == 0 {
		s.rings = [3]complex64{}
	}
	frame += real(s.rings[0]) + real(s.rings[1]) + real(s.rings[2])
	for k := range s.rings {
		s.rings[k] *= stepTurns[k]
	}
	return frame
}

// Corner is where a wave starts anew: at a part of its period it has a value
// and changes from there by a slope in a period.
type Corner struct{ At, Value, Slope float32 }

// Wave is an oscillator of straight pieces between corners, which come in
// their order, the first at 0. It is as good for a slow sweep as for a tone.
type Wave struct {
	Corners []Corner
	Steps
	piece int
	phase uint32 // of 1<<32: a float32 would lose a sixth of a sweep of a minute
}

const period = float32(1 << 32)

// Sawtooth falls back at the start of each period.
func Sawtooth() []Corner { return []Corner{{0, -1, 2}} }

// Pulse stands high for a part of its period.
func Pulse(width float32) []Corner { return []Corner{{0, 1, 0}, {width, -1, 0}} }

// Slope rises for a part of its period and falls for the rest: a triangle at a half.
func Slope(rise float32) []Corner {
	return []Corner{{0, -1, 2 / rise}, {rise, 1, -2 / (1 - rise)}}
}

// Drawn is a curve over a period in so many straight pieces.
func Drawn(pieces int, curve func(phase float32) float32) []Corner {
	corners := make([]Corner, pieces)
	for i := range corners {
		from, to := float32(i)/float32(pieces), float32(i+1)/float32(pieces)
		corners[i] = Corner{from, curve(from), (curve(to) - curve(from)) * float32(pieces)}
	}
	return corners
}

// Process fills a block at a frequency for each frame.
func (w *Wave) Process(out, hertz []float32) {
	for i, frequency := range hertz {
		step := pace(frequency)
		w.run(step, 0)
		value, slope := w.plain()
		out[i] = w.Next(value, slope*(step/period))
	}
}

// Restart fills the next frame, in which the wave starts anew from a phase, a
// part of a frame after the last one.
func (w *Wave) Restart(after, phase, hertz float32) float32 {
	if !(after > 0 && after <= 1) {
		after = 0
	}
	step := pace(hertz)
	before := step * after
	w.run(before, 1-after)
	value, slope := w.plain()
	w.Set(phase)
	fresh, other := w.plain()
	w.Add(1-after, fresh-value, (other-slope)*(step/period))
	w.run(step-before, 0)
	value, slope = w.plain()
	return w.Next(value, slope*(step/period))
}

// Set puts the wave at a phase from 0 to 1, with a click if it sounds.
func (w *Wave) Set(phase float32) {
	phase -= float32(math.Floor(float64(phase)))
	w.phase, w.piece = uint32(uint64(phase*period)), 0
	for w.piece+1 < len(w.Corners) && w.Corners[w.piece+1].At <= phase {
		w.piece++
	}
}

// Phase tells where in its period the wave is.
func (w *Wave) Phase() float32 { return float32(w.phase) / period }

func pace(hertz float32) float32 {
	if !(hertz > 0) { // nor is NaN
		return 0
	}
	return min(hertz, Rate/2) * (period / float32(Rate))
}

func (w *Wave) plain() (value, slope float32) {
	corner := &w.Corners[w.piece]
	return corner.Value + corner.Slope*(w.Phase()-corner.At), corner.Slope
}

// run moves the phase on by a step that ends a part of a frame before the next one.
func (w *Wave) run(step, ago float32) {
	phase := uint64(w.phase) + uint64(step)
	for {
		next, end := 0, float32(1)
		if w.piece+1 < len(w.Corners) {
			next = w.piece + 1
			end = w.Corners[next].At
		}
		past := int64(phase) - int64(end*period)
		if past < 0 {
			w.phase = uint32(phase)
			return
		}
		if next == 0 {
			phase = uint64(past)
		}
		w.turn(next, end, ago+float32(past)/max(step, 1), step/period)
	}
}

func (w *Wave) turn(next int, end, ago, step float32) {
	last, corner := &w.Corners[w.piece], &w.Corners[next]
	w.piece = next
	w.Add(ago, corner.Value-last.Value-last.Slope*(end-last.At), (corner.Slope-last.Slope)*step)
}
