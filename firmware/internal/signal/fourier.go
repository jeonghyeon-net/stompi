package signal

import (
	"math"
	"math/bits"

	"github.com/jeonghyeon-net/stompi/firmware/internal/shared"
)

// FFT turns frames of a real sound into their spectrum and back. Its size
// is a power of two from 64 to 1<<21.
//
// It runs a complex FFT of half the size on the even and the odd frames as
// real and imaginary parts, and then tells the two apart, as FFTPACK does
// (https://netlib.org/fftpack/). The complex FFT is Stockham's, of radix 4,
// which needs no bit reversal
// (http://wwwa.pikara.ne.jp/okojisan/otfft-en/stockham3.html). The spectrum
// holds the n/2 bins in groups of four: four real parts, then four imaginary
// ones, so that NEON can multiply four bins at a time. Bin 0 has no imaginary
// part, so its place holds bin n/2, which is real too.
//
// Both ways are passes over n/8 units of four complex numbers each, which may
// run a range of units at a time, in multiples of 8.
type FFT struct {
	units int
	*factors
	work [2][]float32
}

// factors are what the passes multiply by, which all FFTs of one size share.
type factors struct {
	turns [][]float32 // of each pass of radix 4
	split []float32   // e^(-2πik/n)
}

var known shared.Things[int, factors]

func NewFFT(n int) *FFT {
	if n < 64 || n > 1<<21 || n&(n-1) != 0 {
		panic("signal: FFT size")
	}
	all, _ := known.Get(n, func() (*factors, error) { return newFactors(n), nil })
	return &FFT{units: n / 8, factors: all, work: [2][]float32{make([]float32, n), make([]float32, n)}}
}

func newFactors(n int) *factors {
	m := n / 2
	f := &factors{split: make([]float32, n)}
	turn := func(k, n int) (re, im float32) {
		s, c := math.Sincos(-2 * math.Pi * float64(k) / float64(n))
		return float32(c), float32(s)
	}
	for k := range m {
		f.split[2*k], f.split[2*k+1] = turn(k, n)
	}
	for size := m; size >= 4; size /= 4 {
		t := make([]float32, size/4*6)
		for p := range size / 4 {
			for k := range 3 {
				re, im := turn(p*(k+1), size)
				if size == m { // four turns at a time, as the first pass takes them
					at := p&^3*6 + 8*k + p&3
					t[at], t[at+4] = re, im
				} else {
					t[6*p+2*k], t[6*p+2*k+1] = re, im
				}
			}
		}
		f.turns = append(f.turns, t)
	}
	return f
}

// place returns where the real and the imaginary part of bin k are.
func place(k int) (re, im int) {
	re = k&^3<<1 | k&3
	return re, re + 4
}

// passes is the number of passes of the complex FFT, which leaves its result
// in work[passes%2].
func (f *FFT) passes() int { return passes(8 * f.units) }

func passes(n int) int { return bits.TrailingZeros(uint(n)) / 2 }

// result is where the complex FFT ends up.
func (f *FFT) result() []float32 { return f.work[f.passes()%2] }

// pass runs units from to to of a pass of the complex FFT, the first of which
// reads x.
func (f *FFT) pass(i int, x []float32, from, to int) {
	y := f.work[(i+1)%2]
	if i > 0 {
		x = f.work[i%2]
	}
	switch s := 1 << (2 * i); {
	case i == len(f.turns): // what is left when the size is no power of 4
		radix2(&y[4*from], &x[4*from], 2*f.units, to-from)
	case i == 0:
		radix4first(&y[8*from], &x[2*from], f.units, &f.turns[0][6*from], to-from)
	default:
		for from < to {
			p, q := from/s, from%s
			rows, n := (to-from)/s, s
			if q > 0 || rows == 0 {
				rows, n = 1, min(s-q, to-from)
			}
			radix4(&y[2*(4*p*s+q)], &x[2*from], f.units, s, &f.turns[i][6*p], rows, n)
			from += rows * n
		}
	}
}

// part tells the even and the odd frames apart, for units of the spectrum.
func (f *FFT) part(spectrum []float32, from, to int) {
	w := f.result()
	if from == 0 {
		m := 4 * f.units
		spectrum[0], spectrum[4] = w[0]+w[1], w[0]-w[1]
		for k := 1; k < 4; k++ {
			ar, ai, br, bi := w[2*k], w[2*k+1], w[2*(m-k)], -w[2*(m-k)+1]
			tr, ti := f.split[2*k], f.split[2*k+1]
			or, oi := (ar-br)*tr-(ai-bi)*ti, (ar-br)*ti+(ai-bi)*tr
			spectrum[k], spectrum[k+4] = 0.5*(ar+br+oi), 0.5*(ai+bi-or)
		}
		from = 1
	}
	if from < to {
		split(&spectrum[8*from], &w[8*from], &w[8*(f.units-from)-6], &f.split[8*from], to-from)
	}
}

// join is part the other way round, with the real and the imaginary parts
// swapped, which makes the FFT that follows an inverse one. It writes to the
// frames that pass 0 is to read, which are work[0].
func (f *FFT) join(spectrum []float32, from, to int) {
	w := f.work[0]
	if from == 0 {
		w[1], w[0] = spectrum[0]+spectrum[4], spectrum[0]-spectrum[4]
		for k := 1; k < 4; k++ {
			re, im := place(4*f.units - k)
			ar, ai, br, bi := spectrum[k], spectrum[k+4], spectrum[re], -spectrum[im]
			tr, ti := f.split[2*k], -f.split[2*k+1]
			or, oi := (ar-br)*tr-(ai-bi)*ti, (ar-br)*ti+(ai-bi)*tr
			w[2*k+1], w[2*k] = ar+br-oi, ai+bi+or
		}
		from = 1
	}
	if from < to {
		join(&w[8*from], &spectrum[8*from], &spectrum[8*(f.units-from)-8], &f.split[8*from], to-from)
	}
}

// Forward puts the spectrum of x, of the FFT's size, in spectrum, as long.
func (f *FFT) Forward(spectrum, x []float32) {
	for i := range f.passes() {
		f.pass(i, x, 0, f.units)
	}
	f.part(spectrum, 0, f.units)
}

// Inverse turns a spectrum back into frames, n times as loud: whoever needs
// the right level scales by 1/n where it is cheapest.
func (f *FFT) Inverse(x, spectrum []float32) {
	f.join(spectrum, 0, f.units)
	for i := range f.passes() {
		f.pass(i, f.work[0], 0, f.units)
	}
	swap(&x[0], &f.result()[0], f.units)
}

// These are in fft_arm64.s. A complex number is two float32s, sizes and
// distances are in complex numbers, and n and rows*n are units.

//go:noescape
func radix4first(y, x *float32, quarter int, turns *float32, n int)

//go:noescape
func radix4(y, x *float32, quarter, s int, turns *float32, rows, n int)

//go:noescape
func radix2(y, x *float32, half, n int)

//go:noescape
func split(spectrum, w, end, turns *float32, n int)

//go:noescape
func join(w, spectrum, end, turns *float32, n int)

//go:noescape
func swap(y, x *float32, n int)
