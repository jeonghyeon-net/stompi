package signal

import (
	"math"
	"math/bits"

	"github.com/jeonghyeon-net/stompi/firmware/internal/shared"
)

// Transform turns frames of a real sound into their spectrum and back. Its size
// is a power of two from 64 to 1<<21.
//
// It runs a complex fast Fourier transform of half the size on the even and the odd frames as
// real and imaginary parts, and then tells the two apart, as FFTPACK does
// (https://netlib.org/fftpack/). The complex one is Stockham's, of radix 4,
// which needs no bit reversal
// (http://wwwa.pikara.ne.jp/okojisan/otfft-en/stockham3.html). The spectrum
// holds the n/2 bins in groups of four: four real parts, then four imaginary
// ones, so that NEON can multiply four bins at a time. Bin 0 has no imaginary
// part, so its place holds bin n/2, which is real too.
//
// Both ways are passes over n/8 units of four complex numbers each, which may
// run a range of units at a time, in multiples of 8.
type Transform struct {
	units int
	*factors
	work [2][]float32
}

// factors are what the passes multiply by, which all transforms of one size share.
type factors struct {
	turns [][]float32 // of each pass of radix 4
	split []float32   // e^(-2πik/n)
}

var known shared.Things[int, factors]

func NewTransform(size int) *Transform {
	if size < 64 || size > 1<<21 || size&(size-1) != 0 {
		panic("signal: a size that is no power of two")
	}
	all, _ := known.Get(size, func() (*factors, error) { return newFactors(size), nil })
	return &Transform{units: size / 8, factors: all, work: [2][]float32{make([]float32, size), make([]float32, size)}}
}

func newFactors(size int) *factors {
	half := size / 2
	factors := &factors{split: make([]float32, size)}
	turn := func(numerator, denominator int) (real, imaginary float32) {
		s, c := math.Sincos(-2 * math.Pi * float64(numerator) / float64(denominator))
		return float32(c), float32(s)
	}
	for k := range half {
		factors.split[2*k], factors.split[2*k+1] = turn(k, size)
	}
	for size := half; size >= 4; size /= 4 {
		turns := make([]float32, size/4*6)
		for p := range size / 4 {
			for k := range 3 {
				real, imaginary := turn(p*(k+1), size)
				if size == half { // four turns at a time, as the first pass takes them
					at := p&^3*6 + 8*k + p&3
					turns[at], turns[at+4] = real, imaginary
				} else {
					turns[6*p+2*k], turns[6*p+2*k+1] = real, imaginary
				}
			}
		}
		factors.turns = append(factors.turns, turns)
	}
	return factors
}

// place returns where the real and the imaginary part of a bin are.
func place(bin int) (real, imaginary int) {
	real = bin&^3<<1 | bin&3
	return real, real + 4
}

// passes is the number of passes of the complex transform, which leaves its result
// in work[passes%2].
func (f *Transform) passes() int { return passes(8 * f.units) }

func passes(size int) int { return bits.TrailingZeros(uint(size)) / 2 }

// result is where the complex transform ends up.
func (f *Transform) result() []float32 { return f.work[f.passes()%2] }

// pass runs units from to to of a pass of the complex transform, the first of which
// reads the input.
func (f *Transform) pass(index int, input []float32, from, to int) {
	output := f.work[(index+1)%2]
	if index > 0 {
		input = f.work[index%2]
	}
	switch stride := 1 << (2 * index); {
	case index == len(f.turns): // what is left when the size is no power of 4
		radix2(&output[4*from], &input[4*from], 2*f.units, to-from)
	case index == 0:
		radix4First(&output[8*from], &input[2*from], f.units, &f.turns[0][6*from], to-from)
	default:
		for from < to {
			row, column := from/stride, from%stride
			rows, count := (to-from)/stride, stride
			if column > 0 || rows == 0 {
				rows, count = 1, min(stride-column, to-from)
			}
			radix4(&output[2*(4*row*stride+column)], &input[2*from], f.units, stride, &f.turns[index][6*row], rows, count)
			from += rows * count
		}
	}
}

// part tells the even and the odd frames apart, for units of the spectrum.
func (f *Transform) part(spectrum []float32, from, to int) {
	work := f.result()
	if from == 0 {
		m := 4 * f.units
		spectrum[0], spectrum[4] = work[0]+work[1], work[0]-work[1]
		for k := 1; k < 4; k++ {
			ar, ai, br, bi := work[2*k], work[2*k+1], work[2*(m-k)], -work[2*(m-k)+1]
			tr, ti := f.split[2*k], f.split[2*k+1]
			or, oi := (ar-br)*tr-(ai-bi)*ti, (ar-br)*ti+(ai-bi)*tr
			spectrum[k], spectrum[k+4] = 0.5*(ar+br+oi), 0.5*(ai+bi-or)
		}
		from = 1
	}
	if from < to {
		split(&spectrum[8*from], &work[8*from], &work[8*(f.units-from)-6], &f.split[8*from], to-from)
	}
}

// join is part the other way round, with the real and the imaginary parts
// swapped, which makes the transform that follows an inverse one. It writes to the
// frames that pass 0 is to read, which are work[0].
func (f *Transform) join(spectrum []float32, from, to int) {
	work := f.work[0]
	if from == 0 {
		work[1], work[0] = spectrum[0]+spectrum[4], spectrum[0]-spectrum[4]
		for k := 1; k < 4; k++ {
			real, imaginary := place(4*f.units - k)
			ar, ai, br, bi := spectrum[k], spectrum[k+4], spectrum[real], -spectrum[imaginary]
			tr, ti := f.split[2*k], -f.split[2*k+1]
			or, oi := (ar-br)*tr-(ai-bi)*ti, (ar-br)*ti+(ai-bi)*tr
			work[2*k+1], work[2*k] = ar+br-oi, ai+bi+or
		}
		from = 1
	}
	if from < to {
		join(&work[8*from], &spectrum[8*from], &spectrum[8*(f.units-from)-8], &f.split[8*from], to-from)
	}
}

// Forward puts the spectrum of as many samples as the transform has in spectrum.
func (f *Transform) Forward(spectrum, samples []float32) {
	for i := range f.passes() {
		f.pass(i, samples, 0, f.units)
	}
	f.part(spectrum, 0, f.units)
}

// Inverse turns a spectrum back into frames, n times as loud: whoever needs
// the right level scales by 1/n where it is cheapest.
func (f *Transform) Inverse(samples, spectrum []float32) {
	f.join(spectrum, 0, f.units)
	for i := range f.passes() {
		f.pass(i, f.work[0], 0, f.units)
	}
	swap(&samples[0], &f.result()[0], f.units)
}

// These are in fourier_arm64.s. A complex number is two float32s, sizes and
// distances are in complex numbers, and n and rows*n are units.

//go:noescape
func radix4First(output, input *float32, quarter int, turns *float32, count int)

//go:noescape
func radix4(output, input *float32, quarter, stride int, turns *float32, rows, count int)

//go:noescape
func radix2(output, input *float32, half, count int)

//go:noescape
func split(spectrum, work, end, turns *float32, count int)

//go:noescape
func join(work, spectrum, end, turns *float32, count int)

//go:noescape
func swap(output, input *float32, count int)
