package effect

import "math"

// stackParts are the resistors, in ohms, and the capacitors, in farads, of the
// tone controls between the tubes of an amp: treble, bass and mid pots, slope
// resistor; treble, bass and mid capacitors.
type stackParts struct{ r1, r2, r3, r4, c1, c2, c3 float64 }

// response returns the polynomials in s, from the constant up, that the
// circuit divides, with its pots from 0 to 1: the tone stack of D. T. Yeh and
// J. O. Smith (DAFx-06).
func (z *stackParts) response(t, m, l float64) (b, a [4]float64) {
	r1, r2, r3, r4, c1, c2, c3 := z.r1, z.r2, z.r3, z.r4, z.c1, z.c2, z.c3
	c123 := c1 * c2 * c3
	b[1] = t*c1*r1 + m*c3*r3 + l*(c1+c2)*r2 + (c1+c2)*r3
	b[2] = t*c1*(c2+c3)*r1*r4 + (m-m*m)*(c1+c2)*c3*r3*r3 + m*c1*c3*r1*r3 +
		l*(c1*c2*r1*r2+c1*(c2+c3)*r2*r4) + l*m*(c1+c2)*c3*r2*r3 +
		c1*c2*r1*r3 + c1*(c2+c3)*r3*r4
	b[3] = l*m*c123*(r1+r4)*r2*r3 + (m-m*m)*c123*(r1+r4)*r3*r3 +
		t*(1-m)*c123*r1*r3*r4 + t*l*c123*r1*r2*r4
	a[0] = 1
	a[1] = c1*r1 + (c1+c2)*r3 + (c2+c3)*r4 + m*c3*r3 + l*(c1+c2)*r2
	a[2] = m*(c1*c3*r1*r3-c2*c3*r3*r4) + (m-m*m)*(c1+c2)*c3*r3*r3 + l*m*(c1+c2)*c3*r2*r3 +
		l*(c1*c2*r1*r2+(c1*c2+c1*c3+c2*c3)*r2*r4) +
		c1*(c2+c3)*r1*r4 + c1*c2*r1*r3 + (c1*c2+c1*c3+c2*c3)*r3*r4
	a[3] = l*m*c123*(r1+r4)*r2*r3 + (m-m*m)*c123*(r1+r4)*r3*r3 + (1-m)*c123*r1*r3*r4 + l*c123*r1*r2*r4
	return b, a
}

// toneStack plays the parts at four times the rate. It runs in float64, since
// its poles are close to 1.
type toneStack struct {
	parts      *stackParts
	now        [3]float64 // treble, mid, bass
	ready      bool
	b          [4]float64
	a          [4]float64
	z1, z2, z3 float64
}

// tune turns the response into a filter by the bilinear transform.
func (s *toneStack) tune() {
	b, a := s.parts.response(s.now[0], s.now[1], s.now[2])
	const c = 2 * 4 * Rate
	digital := func(p [4]float64) [4]float64 {
		p0, p1, p2, p3 := p[0], p[1]*c, p[2]*c*c, p[3]*c*c*c
		return [4]float64{p0 + p1 + p2 + p3, 3*p0 + p1 - p2 - 3*p3, 3*p0 - p1 - p2 + 3*p3, p0 - p1 + p2 - p3}
	}
	s.b, s.a = digital(b), digital(a)
	for i := range s.b {
		s.b[i] /= s.a[0]
	}
	for i := 3; i >= 0; i-- {
		s.a[i] /= s.a[0]
	}
}

// run filters a block. The pots glide, and the filter follows every 16
// frames of the usual rate.
func (s *toneStack) run(x []float32, pots [3]float32) {
	const step = 64
	for len(x) > 0 {
		n := min(step, len(x))
		moved := !s.ready
		for i, v := range pots {
			d := float64(v) - s.now[i]
			if !s.ready || math.Abs(d) < 1e-4 {
				s.now[i] = float64(v)
			} else {
				s.now[i] += 0.002 / 4 * float64(n) * d
			}
			moved = moved || d != 0
		}
		if s.ready = true; moved {
			s.tune()
		}
		b, a := s.b, s.a
		z1, z2, z3 := s.z1, s.z2, s.z3
		for i, v := range x[:n] {
			v := float64(v)
			y := b[0]*v + z1
			z1 = b[1]*v - a[1]*y + z2
			z2 = b[2]*v - a[2]*y + z3
			z3 = b[3]*v - a[3]*y
			x[i] = float32(y)
		}
		s.z1, s.z2, s.z3 = z1, z2, z3
		x = x[n:]
	}
}
