package dsp

import (
	"math"
	"math/bits"
)

// FFT turns frames of a real sound into their spectrum and back. Its size
// is a power of two from 64 to 32768.
//
// It runs a complex FFT of half the size on the even and the odd frames as
// real and imaginary parts, and then tells the two apart, as FFTPACK does
// (https://netlib.org/fftpack/). The spectrum holds the n/2 bins in groups
// of four: four real parts, then four imaginary ones, so that NEON can
// multiply four bins at a time. Bin 0 has no imaginary part, so its place
// holds bin n/2, which is real too.
type FFT struct {
	order []int32     // where each complex frame goes: bit reversed
	turns []complex64 // the twiddles of each stage, one stage after another
	split []complex64 // e^(-2πik/n)
	work  []complex64
}

func NewFFT(n int) *FFT {
	if n < 64 || n > 32768 || n&(n-1) != 0 {
		panic("dsp: FFT size")
	}
	m := n / 2
	f := &FFT{order: make([]int32, m), split: make([]complex64, m), work: make([]complex64, m)}
	shift := bits.UintSize - bits.TrailingZeros(uint(m))
	for k := range f.order {
		f.order[k] = int32(bits.Reverse(uint(k)) >> shift)
	}
	turn := func(k, n int) complex64 {
		s, c := math.Sincos(-2 * math.Pi * float64(k) / float64(n))
		return complex(float32(c), float32(s))
	}
	for h := 1; h < m; h *= 2 {
		for j := range h {
			f.turns = append(f.turns, turn(j, 2*h))
		}
	}
	for k := range f.split {
		f.split[k] = turn(k, n)
	}
	return f
}

// place returns where the real and the imaginary part of bin k are.
func place(k int) (re, im int) {
	re = k&^3<<1 | k&3
	return re, re + 4
}

func conj(z complex64) complex64 { return complex(real(z), -imag(z)) }

// Forward puts the spectrum of x, of the FFT's size, in spectrum, as long.
func (f *FFT) Forward(spectrum, x []float32) {
	w, m := f.work, len(f.work)
	for k, j := range f.order {
		w[j] = complex(x[2*k], x[2*k+1])
	}
	f.butterflies()
	spectrum[0], spectrum[4] = real(w[0])+imag(w[0]), real(w[0])-imag(w[0])
	for k := 1; k < m; k++ {
		a, b := w[k], conj(w[m-k])
		o := (a - b) * f.split[k]
		re, im := place(k)
		spectrum[re], spectrum[im] = 0.5*(real(a+b)+imag(o)), 0.5*(imag(a+b)-real(o))
	}
}

// Inverse turns a spectrum back into frames, n times as loud: whoever needs
// the right level scales by 1/n where it is cheapest.
func (f *FFT) Inverse(x, spectrum []float32) {
	w, m := f.work, len(f.work)
	bin := func(k int) complex64 {
		re, im := place(k)
		return complex(spectrum[re], spectrum[im])
	}
	low, top := spectrum[0], spectrum[4]
	w[0] = complex(low+top, top-low) // the conjugate, for the inverse by the forward butterflies
	for k := 1; k < m; k++ {
		a, b := bin(k), conj(bin(m-k))
		o := (a - b) * conj(f.split[k])
		w[f.order[k]] = conj(a + b + complex(-imag(o), real(o)))
	}
	f.butterflies()
	for k, z := range w {
		x[2*k], x[2*k+1] = real(z), -imag(z)
	}
}

// butterflies runs the stages of a radix-2 FFT on work, which is in bit
// reversed order.
func (f *FFT) butterflies() {
	w := f.work
	for h := 1; h < len(w); h *= 2 {
		turns := f.turns[h-1 : 2*h-1]
		for s := 0; s < len(w); s += 2 * h {
			a, b := w[s:s+h], w[s+h:s+2*h]
			for j, t := range turns {
				v := b[j] * t
				a[j], b[j] = a[j]+v, a[j]-v
			}
		}
	}
}
