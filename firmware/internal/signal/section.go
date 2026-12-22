package signal

import "math"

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
func (shape Shape) At(hz, q, decibels float32) Curve {
	g, k := Tan(math.Pi*min(hz, 0.49*Rate)/Rate), 1/q
	a := Exp2(decibels * (math.Log2E * math.Ln10 / 40))
	var x, band, low float32 = 1, 0, 0
	switch shape {
	case Bell:
		k /= a
		band = k * (a*a - 1)
	case LowShelf:
		g /= root(a)
		band, low = k*(a-1), a*a-1
	case HighShelf:
		g *= root(a)
		x, band, low = a*a, k*(1-a)*a, 1-a*a
	case LowPass:
		x, low = 0, 1
	case HighPass:
		band, low = -k, -1
	}
	return mixed(g, k, x, band, low)
}

// Notch returns a curve that takes away a part of what is around a frequency.
func Notch(hz, q, part float32) Curve {
	return mixed(Tan(math.Pi*min(hz, 0.49*Rate)/Rate), 1/q, 1, -part/q, 0)
}

// mixed is the curve of a filter whose input, band and low pass are added up.
func mixed(g, k, x, band, low float32) Curve {
	a1 := 1 / (1 + g*(g+k))
	a2 := g * a1
	a3 := g * a2
	return Curve{x + band*a2 + low*a3, band*a1 + low*a2, low*(1-a3) - band*a2, 1 - 2*a2*(g+k), 2 * a2, 2 * a3}
}

func root(x float32) float32 { return float32(math.Sqrt(float64(x))) }

// Set gives the section a curve at once.
func (s *Section) Set(r Curve) { s.now, s.to, s.step, s.moving = r, r, Curve{}, false }

// Move takes the section to a curve over the next frames that it filters.
func (s *Section) Move(r Curve, frames int) {
	s.to, s.moving = r, true
	for i := range r {
		s.step[i] = (r[i] - s.now[i]) / float32(frames)
	}
}

// Filter runs a block through one section after another.
func Filter(x []float32, sections ...*Section) {
	for len(sections) > 0 {
		n := min(len(sections), 4)
		if n > 1 && len(x) > 3 {
			through := Section{now: Curve{1}}
			four := [4]*Section{&through, &through, &through, &through}
			copy(four[:], sections[:n])
			cascade(&x[0], len(x), &four)
		} else {
			for _, s := range sections[:n] {
				s.run(x)
			}
		}
		for _, s := range sections[:n] {
			if s.moving {
				s.Set(s.to)
			}
		}
		sections = sections[n:]
	}
}

func (s *Section) run(x []float32) {
	first, second, now := s.state[0], s.state[1], s.now
	for i, v := range x {
		way := v - second
		x[i] = now[0]*v + now[1]*first + now[2]*second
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
func cascade(x *float32, frames int, sections *[4]*Section)
