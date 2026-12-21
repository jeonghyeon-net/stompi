package dsp

import "math"

// halfband is the filter of Oversampler: a halfband low pass of 47 taps,
// windowed by Kaiser (beta 8), which passes up to 0.4 of the lower rate and
// stops 80 dB from 0.6 on. Every other tap but the middle one is 0.
var halfband = func() (taps [47]float32) {
	const n, beta = len(taps), 8.0
	bessel := func(x float64) float64 {
		s, t := 1.0, 1.0
		for k := 1; k < 30; k++ {
			t *= x / (2 * float64(k))
			s += t * t
		}
		return s
	}
	for i := range taps {
		m := float64(i - n/2)
		sinc := 0.5
		if m != 0 {
			sinc = math.Sin(math.Pi*m/2) / (math.Pi * m)
		}
		r := 2*float64(i)/float64(n-1) - 1
		taps[i] = float32(sinc * bessel(beta*math.Sqrt(1-r*r)) / bessel(beta))
	}
	return taps
}()

// even is every other tap of halfband, from the first: the others are 0 but
// the middle one, which is 0.5.
var even = func() (e [len(halfband)/2 + 1]float32) {
	for j := range e {
		e[j] = halfband[2*j]
	}
	return e
}()

// Oversampler runs a curve that makes harmonics, such as a clipper, at twice
// the rate, so that the harmonics above half the rate do not fold back as
// hiss. It passes up to 18 kHz and delays by 23 frames of the doubled rate,
// about 0.24 ms.
type Oversampler struct {
	in  [2 * 32]float32 // the last frames at the rate, twice over
	out [2 * 64]float32 // and at the doubled rate
	i   int
	o   int
}

// Process runs f on a frame at twice the rate.
func (s *Oversampler) Process(x float32, f func(float32) float32) float32 {
	s.i = (s.i + 1) & 31
	s.in[s.i], s.in[s.i+32] = x, x
	in := s.in[s.i+32-len(even)+1 : s.i+33]
	var a float32
	for j, t := range even {
		a += t * in[len(in)-1-j]
	}
	s.push(f(2 * a))
	s.push(f(in[len(in)-1-11]))
	out := s.out[s.o+64-46 : s.o+65]
	var b float32
	for j, t := range even {
		b += t * out[len(out)-1-2*j]
	}
	return b + 0.5*out[len(out)-1-23]
}

func (s *Oversampler) push(v float32) {
	s.o = (s.o + 1) & 63
	s.out[s.o], s.out[s.o+64] = v, v
}
