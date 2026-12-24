package signal

import (
	"math"
)

// Shape is what a Section does to the sound around its frequency.
type Shape int

const (
	Bell Shape = iota
	LowShelf
	HighShelf
	LowPass
	HighPass
)

// Curve is what a Section multiplies by: the input, its first and its second
// state, for what comes out; then for the first state itself, for both states
// across, and for the way from the second to the input.
type Curve [6]float32

// Section is a filter of second order: a state variable filter integrated
// by trapezoids, whose outputs are mixed into each shape, after Andrew
// Simper, "Solving the continuous SVF equations using trapezoidal
// integration and equivalent currents" (Cytomic, 2013). Its curves are
// those of Robert Bristow-Johnson's cookbook, and it stays quiet while they
// move.
type Section struct {
	state     [2]float32
	now, step Curve // cascade reads up to here
	_         [2]float32
	to        Curve
	moving    bool
}

// At returns the curve of a shape at a frequency.
func (shape Shape) At(frequency, quality, decibels float32) Curve {
	g, k := Tan(math.Pi*min(frequency, 0.49*Rate)/Rate), 1/quality
	a := Exp2(decibels * (math.Log2E * math.Ln10 / 40))
	var input, band, low float32 = 1, 0, 0
	switch shape {
	case Bell:
		k /= a
		band = k * (a*a - 1)
	case LowShelf:
		g /= root(a)
		band, low = k*(a-1), a*a-1
	case HighShelf:
		g *= root(a)
		input, band, low = a*a, k*(1-a)*a, 1-a*a
	case LowPass:
		input, low = 0, 1
	case HighPass:
		band, low = -k, -1
	}
	return mixed(g, k, input, band, low)
}

// Notch returns a curve that takes away a part of what is around a frequency.
func Notch(frequency, quality, part float32) Curve {
	return mixed(Tan(math.Pi*min(frequency, 0.49*Rate)/Rate), 1/quality, 1, -part/quality, 0)
}

// Ratio returns the curve of an analog circuit whose response is one polynomial over
// another, each given by its constant, its slope and its curve against s.
func Ratio(above, below [3]float32) Curve {
	frequency := root(below[0] / below[2])
	k := below[1] * frequency / below[0]
	low, band, high := above[0]/below[0], above[1]*frequency/below[0], above[2]/below[2]
	return mixed(Tan(min(frequency/(2*Rate), 1.5)), k, high, band-k*high, low-high)
}

// Fraction returns the curve of one polynomial over another, each given by its constant, its slope and its curve against
// the tangent of half the angle of a frame.
func Fraction(above, below [3]float64) Curve {
	frequency := math.Sqrt(below[0] / below[2])
	k := below[1] * frequency / below[0]
	low, band, high := above[0]/below[0], above[1]*frequency/below[0], above[2]/below[2]
	return mixed(float32(frequency), float32(k), float32(high), float32(band-k*high), float32(low-high))
}

// mixed is the curve of a filter whose input, band and low pass are added up.
func mixed(g, k, input, band, low float32) Curve {
	a1 := 1 / (1 + g*(g+k))
	a2 := g * a1
	a3 := g * a2
	return Curve{input + band*a2 + low*a3, band*a1 + low*a2, low*(1-a3) - band*a2, 1 - 2*a2*(g+k), 2 * a2, 2 * a3}
}

func root(x float32) float32 { return float32(math.Sqrt(float64(x))) }

// Set gives the section a curve at once.
func (s *Section) Set(curve Curve) { s.now, s.to, s.step, s.moving = curve, curve, Curve{}, false }

// Move takes the section to a curve over the next frames that it filters.
func (s *Section) Move(curve Curve, frames int) {
	s.to, s.moving = curve, true
	for i := range curve {
		s.step[i] = (curve[i] - s.now[i]) / float32(frames)
	}
}

// Filter runs a block through one section after another.
func Filter(samples []float32, sections ...*Section) {
	for len(sections) > 0 {
		count := min(len(sections), 4)
		if count > 1 && len(samples) > 3 {
			through := Section{now: Curve{1}}
			four := [4]*Section{&through, &through, &through, &through}
			copy(four[:], sections[:count])
			cascade(&samples[0], len(samples), &four)
		} else {
			for _, section := range sections[:count] {
				section.run(samples)
			}
		}
		for _, section := range sections[:count] {
			if section.moving {
				section.Set(section.to)
			}
		}
		sections = sections[count:]
	}
}

// Answer is what sections make of a steady wave that turns by an angle every frame, given
// as a point on the unit circle.
func Answer(turn complex128, sections []Section) complex128 {
	above, below := complex128(1), complex128(1)
	for i := range sections {
		var c [6]complex128
		for j, v := range sections[i].now {
			c[j] = complex(float64(v), 0)
		}
		first := turn - c[3]
		whole := first*(turn-1+c[5]) + c[4]*c[4]
		above *= c[0]*whole + c[1]*c[4]*(turn-1) + c[2]*(c[4]*c[4]+c[5]*first)
		below *= whole
	}
	return above / below
}

func (s *Section) run(samples []float32) {
	first, second, now := s.state[0], s.state[1], s.now
	for i, v := range samples {
		way := v - second
		samples[i] = now[0]*v + now[1]*first + now[2]*second
		first, second = now[3]*first+now[4]*way, second+now[4]*first+now[5]*way
		if s.moving {
			for j := range now {
				now[j] += s.step[j]
			}
		}
	}
	s.state = [2]float32{first, second}
}

// cascade runs at least 3 frames through four sections at once, each of which
// is a frame behind the one before it. It is in section_arm64.s.
//
//go:noescape
func cascade(input *float32, frames int, sections *[4]*Section)
