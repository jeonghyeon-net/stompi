package effect

import (
	"math"
	"math/cmplx"
)

// stackParts are the resistors, in ohms, and the capacitors, in farads, of the
// tone controls between the tubes of an amp: treble, bass and middle pots, slope
// resistor; treble, bass and middle capacitors.
type stackParts struct{ r1, r2, r3, r4, c1, c2, c3 float64 }

// response returns the polynomials in s, from the constant up, that the
// circuit divides, with its pots from 0 to 1: the tone stack of D. T. Yeh and
// J. O. Smith (DAFx-06).
func (z *stackParts) response(treble, middle, bass float64) (numerator, denominator [4]float64) {
	r1, r2, r3, r4, c1, c2, c3 := z.r1, z.r2, z.r3, z.r4, z.c1, z.c2, z.c3
	c123 := c1 * c2 * c3
	numerator[1] = treble*c1*r1 + middle*c3*r3 + bass*(c1+c2)*r2 + (c1+c2)*r3
	numerator[2] = treble*c1*(c2+c3)*r1*r4 + (middle-middle*middle)*(c1+c2)*c3*r3*r3 + middle*c1*c3*r1*r3 +
		bass*(c1*c2*r1*r2+c1*(c2+c3)*r2*r4) + bass*middle*(c1+c2)*c3*r2*r3 +
		c1*c2*r1*r3 + c1*(c2+c3)*r3*r4
	numerator[3] = bass*middle*c123*(r1+r4)*r2*r3 + (middle-middle*middle)*c123*(r1+r4)*r3*r3 +
		treble*(1-middle)*c123*r1*r3*r4 + treble*bass*c123*r1*r2*r4
	denominator[0] = 1
	denominator[1] = c1*r1 + (c1+c2)*r3 + (c2+c3)*r4 + middle*c3*r3 + bass*(c1+c2)*r2
	denominator[2] = middle*(c1*c3*r1*r3-c2*c3*r3*r4) + (middle-middle*middle)*(c1+c2)*c3*r3*r3 + bass*middle*(c1+c2)*c3*r2*r3 +
		bass*(c1*c2*r1*r2+(c1*c2+c1*c3+c2*c3)*r2*r4) +
		c1*(c2+c3)*r1*r4 + c1*c2*r1*r3 + (c1*c2+c1*c3+c2*c3)*r3*r4
	denominator[3] = bass*middle*c123*(r1+r4)*r2*r3 + (middle-middle*middle)*c123*(r1+r4)*r3*r3 + (1-middle)*c123*r1*r3*r4 + bass*c123*r1*r2*r4
	return numerator, denominator
}

// answer is how large the circuit makes a steady wave.
func (z *stackParts) answer(pots [3]float32, frequency float64) float64 {
	angle := 2 * math.Pi * frequency
	numerator, denominator := z.response(float64(pots[0]), float64(pots[1]), float64(pots[2]))
	at := func(p [4]float64) complex128 {
		return complex(p[0]-p[2]*angle*angle, (p[1]-p[3]*angle*angle)*angle)
	}
	return cmplx.Abs(at(numerator) / at(denominator))
}

// toneStack plays the parts at four times the rate. It runs in float64, since
// its poles are close to 1.
type toneStack struct {
	parts       *stackParts
	now         [3]float64 // treble, middle, bass
	ready       bool
	numerator   [4]float64
	denominator [4]float64
	z1, z2, z3  float64
}

// tune turns the response into a filter by the bilinear transform.
func (s *toneStack) tune() {
	numerator, denominator := s.parts.response(s.now[0], s.now[1], s.now[2])
	const c = 2 * 4 * Rate
	digital := func(polynomial [4]float64) [4]float64 {
		p0, p1, p2, p3 := polynomial[0], polynomial[1]*c, polynomial[2]*c*c, polynomial[3]*c*c*c
		return [4]float64{p0 + p1 + p2 + p3, 3*p0 + p1 - p2 - 3*p3, 3*p0 - p1 - p2 + 3*p3, p0 - p1 + p2 - p3}
	}
	s.numerator, s.denominator = digital(numerator), digital(denominator)
	for i := range s.numerator {
		s.numerator[i] /= s.denominator[0]
	}
	for i := 3; i >= 0; i-- {
		s.denominator[i] /= s.denominator[0]
	}
}

// run filters a block. The pots glide, and the filter follows every 16
// frames of the usual rate.
func (s *toneStack) run(samples []float32, pots [3]float32) {
	const step = 64
	for len(samples) > 0 {
		count := min(step, len(samples))
		moved := !s.ready
		for i, v := range pots {
			away := float64(v) - s.now[i]
			if !s.ready || math.Abs(away) < 1e-4 {
				s.now[i] = float64(v)
			} else {
				s.now[i] += 0.002 / 4 * float64(count) * away
			}
			moved = moved || away != 0
		}
		if s.ready = true; moved {
			s.tune()
		}
		numerator, denominator := s.numerator, s.denominator
		z1, z2, z3 := s.z1, s.z2, s.z3
		for i, v := range samples[:count] {
			v := float64(v)
			y := numerator[0]*v + z1
			z1 = numerator[1]*v - denominator[1]*y + z2
			z2 = numerator[2]*v - denominator[2]*y + z3
			z3 = numerator[3]*v - denominator[3]*y
			samples[i] = float32(y)
		}
		s.z1, s.z2, s.z3 = z1, z2, z3
		samples = samples[count:]
	}
}
