package signal

// The half-band low passes here are pairs of chains of allpass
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
	wide   = [4][2]float32{{0.039713511, 0.14738241}, {0.29535283, 0.45400222}, {0.60265482, 0.73267181}, {0.84526687, 0.94828092}}
	narrow = [2][2]float32{{0.061845868, 0.23149496}, {0.47898056, 0.79823369}}
)

// Twice takes a sound to twice the rate and back, for a curve that makes
// harmonics, such as a clipper: those above half the rate do not fold back as
// hiss. It passes up to 20 kHz and delays the guitar's band by about 3.6
// frames of the doubled rate each way, 75 µs in all.
type Twice struct{ up, down [4][2]float32 }

// Up makes twice as many samples.
func (t *Twice) Up(doubled, samples []float32) {
	double4(&doubled[:2*len(samples)][0], &samples[0], len(samples), &wide, &t.up)
}

// Down makes samples of twice as many.
func (t *Twice) Down(samples, doubled []float32) {
	halve4(&samples[0], &doubled[:2*len(samples)][0], len(samples), &wide, &t.down)
}

// Quad is Twice at four times the rate, for curves that clip hard. It delays
// the guitar's band by about 110 µs in all.
type Quad struct {
	outer    Twice
	up, down [2][2]float32
	half     [512]float32
}

// Up makes four times as many samples, of 256 at most.
func (q *Quad) Up(quadrupled, samples []float32) {
	q.outer.Up(q.half[:], samples)
	double2(&quadrupled[:4*len(samples)][0], &q.half[0], 2*len(samples), &narrow, &q.up)
}

// Down makes samples of four times as many.
func (q *Quad) Down(samples, quadrupled []float32) {
	halve2(&q.half[0], &quadrupled[:4*len(samples)][0], 2*len(samples), &narrow, &q.down)
	q.outer.Down(samples, q.half[:])
}

// These are in oversample_arm64.s: each has a chain of 4 or 2 sections for the
// even and the odd frames of the higher rate, side by side.

//go:noescape
func double4(out, in *float32, frames int, sections, state *[4][2]float32)

//go:noescape
func double2(out, in *float32, frames int, sections, state *[2][2]float32)

//go:noescape
func halve4(out, in *float32, frames int, sections, state *[4][2]float32)

//go:noescape
func halve2(out, in *float32, frames int, sections, state *[2][2]float32)
