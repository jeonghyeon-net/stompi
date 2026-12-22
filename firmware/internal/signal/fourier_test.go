package signal

import (
	"math"
	"math/cmplx"
	"math/rand/v2"
	"testing"
)

// reference is a recursive FFT in float64.
func reference(x []complex128) []complex128 {
	n := len(x)
	if n == 1 {
		return []complex128{x[0]}
	}
	even, odd := make([]complex128, n/2), make([]complex128, n/2)
	for i := range n / 2 {
		even[i], odd[i] = x[2*i], x[2*i+1]
	}
	e, o := reference(even), reference(odd)
	y := make([]complex128, n)
	for k := range n / 2 {
		t := cmplx.Rect(1, -2*math.Pi*float64(k)/float64(n)) * o[k]
		y[k], y[k+n/2] = e[k]+t, e[k]-t
	}
	return y
}

// dft is the definition, for the sizes for which it is quick enough.
func dft(x []complex128) []complex128 {
	y := make([]complex128, len(x))
	for k := range y {
		for i, v := range x {
			y[k] += v * cmplx.Rect(1, -2*math.Pi*float64(k*i%len(x))/float64(len(x)))
		}
	}
	return y
}

func TestFFT(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	for n := 64; n <= 1<<17; n *= 2 {
		x, z := make([]float32, n), make([]complex128, n)
		for i := range x {
			x[i] = r.Float32()*2 - 1
			z[i] = complex(float64(x[i]), 0)
		}
		want := reference(z)
		if n <= 2048 {
			want = dft(z)
		}
		f := NewFFT(n)
		spectrum := make([]float32, n)
		f.Forward(spectrum, x)
		var worst, most float64
		for k := 0; k <= n/2; k++ {
			re, im := place(k % (n / 2))
			got := complex(float64(spectrum[re]), float64(spectrum[im]))
			switch k {
			case 0:
				got = complex(float64(spectrum[0]), 0)
			case n / 2:
				got = complex(float64(spectrum[4]), 0)
			}
			worst = max(worst, cmplx.Abs(got-want[k]))
			most = max(most, cmplx.Abs(want[k]))
		}
		back := make([]float32, n)
		f.Inverse(back, spectrum)
		var round float64
		for i := range x {
			round = max(round, math.Abs(float64(back[i])/float64(n)-float64(x[i])))
		}
		t.Logf("%5d: %.1e of the peak bin, %.1e back", n, worst/most, round)
		if worst/most > 1e-5 || round > 1e-5 {
			t.Errorf("%d: off by %.1e of the peak bin, %.1e back", n, worst/most, round)
		}
	}
}

func BenchmarkFFT(b *testing.B) {
	f := NewFFT(128)
	x, s := make([]float32, 128), make([]float32, 128)
	for b.Loop() {
		f.Forward(s, x)
		f.Inverse(x, s)
	}
}
