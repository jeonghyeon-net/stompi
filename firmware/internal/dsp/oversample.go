package dsp

// The halfband low passes here are pairs of chains of allpass
// sections, as in Valenzuela and Constantinides, "Digital signal processing
// schemes for efficient interpolation and decimation" (IEE Proceedings,
// 1983): elliptic designs, whose coefficients alternate between the two
// chains. Unlike a linear phase filter they delay the guitar's band by only a
// few frames.
//
// wide passes up to 0.208 of its rate (20 kHz at 96 kHz) and stops 100 dB from
// 0.292 on; narrow, for the second doubling, passes up to 0.104 and stops
// 84 dB from 0.396 on, which is all that folds back below 20 kHz.
var (
	wide   = [2][4]float32{{0.039713511, 0.29535283, 0.60265482, 0.84526687}, {0.14738241, 0.45400222, 0.73267181, 0.94828092}}
	narrow = [2][2]float32{{0.061845868, 0.47898056}, {0.23149496, 0.79823369}}
)

// sections is a chain of up to four sections (a + 1/z) / (1 + a/z).
type sections struct{ x, y [4]float32 }

func (p *sections) run(c []float32, v float32) float32 {
	for i, a := range c {
		y := a*(v-p.y[i]) + p.x[i]
		p.x[i], p.y[i] = v, y
		v = y
	}
	return v
}

// halfband doubles or halves the rate through one design.
type halfband struct{ even, odd sections }

func (h *halfband) up(even, odd []float32, x float32) (float32, float32) {
	return h.even.run(even, x), h.odd.run(odd, x)
}

func (h *halfband) down(even, odd []float32, a, b float32) float32 {
	return 0.5 * (h.even.run(even, b) + h.odd.run(odd, a))
}

// Oversampler runs a curve that makes harmonics, such as a clipper, at twice
// the rate, so that the harmonics above half the rate do not fold back as
// hiss. It passes up to 20 kHz and delays the guitar's band by about 3.6
// frames of the doubled rate each way, 75 µs in all. Up and Down may be used
// instead of Process, with what runs between them.
type Oversampler struct{ in, out halfband }

// Up returns a frame as two at twice the rate.
func (s *Oversampler) Up(x float32) (float32, float32) { return s.in.up(wide[0][:], wide[1][:], x) }

// Down returns two frames at twice the rate as one.
func (s *Oversampler) Down(a, b float32) float32 { return s.out.down(wide[0][:], wide[1][:], a, b) }

// Process runs f on a frame at twice the rate.
func (s *Oversampler) Process(x float32, f func(float32) float32) float32 {
	a, b := s.Up(x)
	return s.Down(f(a), f(b))
}

// Oversampler4 is Oversampler at four times the rate, for curves that clip
// hard. It delays the guitar's band by about 110 µs in all.
type Oversampler4 struct {
	outer   Oversampler
	in, out halfband
}

// Up returns a frame as four at four times the rate.
func (s *Oversampler4) Up(x float32) [4]float32 {
	a, b := s.outer.Up(x)
	var v [4]float32
	v[0], v[1] = s.in.up(narrow[0][:], narrow[1][:], a)
	v[2], v[3] = s.in.up(narrow[0][:], narrow[1][:], b)
	return v
}

// Down returns four frames at four times the rate as one.
func (s *Oversampler4) Down(v [4]float32) float32 {
	return s.outer.Down(s.out.down(narrow[0][:], narrow[1][:], v[0], v[1]), s.out.down(narrow[0][:], narrow[1][:], v[2], v[3]))
}

// Process runs f on a frame at four times the rate.
func (s *Oversampler4) Process(x float32, f func(float32) float32) float32 {
	v := s.Up(x)
	for i := range v {
		v[i] = f(v[i])
	}
	return s.Down(v)
}

// Oversampler8 is Oversampler at eight times the rate, for the hardest
// clipping, whose harmonics would still fold back at four times.
type Oversampler8 struct {
	outer   Oversampler4
	in, out halfband
}

// Up returns a frame as eight at eight times the rate.
func (s *Oversampler8) Up(x float32) [8]float32 {
	var v [8]float32
	for i, a := range s.outer.Up(x) {
		v[2*i], v[2*i+1] = s.in.up(narrow[0][:], narrow[1][:], a)
	}
	return v
}

// Down returns eight frames at eight times the rate as one.
func (s *Oversampler8) Down(v [8]float32) float32 {
	var w [4]float32
	for i := range w {
		w[i] = s.out.down(narrow[0][:], narrow[1][:], v[2*i], v[2*i+1])
	}
	return s.outer.Down(w)
}
