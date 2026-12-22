package signal

import (
	"math"
	"math/cmplx"
	"math/rand/v2"
	"testing"
)

// reference is a recursive transform in float64.
func reference(input []complex128) []complex128 {
	size := len(input)
	if size == 1 {
		return []complex128{input[0]}
	}
	even, odd := make([]complex128, size/2), make([]complex128, size/2)
	for i := range size / 2 {
		even[i], odd[i] = input[2*i], input[2*i+1]
	}
	evens, odds := reference(even), reference(odd)
	output := make([]complex128, size)
	for k := range size / 2 {
		t := cmplx.Rect(1, -2*math.Pi*float64(k)/float64(size)) * odds[k]
		output[k], output[k+size/2] = evens[k]+t, evens[k]-t
	}
	return output
}

// plain is the definition, for the sizes for which it is quick enough.
func plain(input []complex128) []complex128 {
	output := make([]complex128, len(input))
	for k := range output {
		for i, v := range input {
			output[k] += v * cmplx.Rect(1, -2*math.Pi*float64(k*i%len(input))/float64(len(input)))
		}
	}
	return output
}

func TestTransform(t *testing.T) {
	random := rand.New(rand.NewPCG(5, 6))
	for n := 64; n <= 1<<17; n *= 2 {
		samples, complexes := make([]float32, n), make([]complex128, n)
		for i := range samples {
			samples[i] = random.Float32()*2 - 1
			complexes[i] = complex(float64(samples[i]), 0)
		}
		want := reference(complexes)
		if n <= 2048 {
			want = plain(complexes)
		}
		fourier := NewTransform(n)
		spectrum := make([]float32, n)
		fourier.Forward(spectrum, samples)
		var worst, most float64
		for k := 0; k <= n/2; k++ {
			real, imaginary := place(k % (n / 2))
			got := complex(float64(spectrum[real]), float64(spectrum[imaginary]))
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
		fourier.Inverse(back, spectrum)
		var round float64
		for i := range samples {
			round = max(round, math.Abs(float64(back[i])/float64(n)-float64(samples[i])))
		}
		t.Logf("%5d: %.1e of the peak bin, %.1e back", n, worst/most, round)
		if worst/most > 1e-5 || round > 1e-5 {
			t.Errorf("%d: off by %.1e of the peak bin, %.1e back", n, worst/most, round)
		}
	}
}

func BenchmarkTransform(b *testing.B) {
	fourier := NewTransform(128)
	samples, spectrum := make([]float32, 128), make([]float32, 128)
	for b.Loop() {
		fourier.Forward(spectrum, samples)
		fourier.Inverse(samples, spectrum)
	}
}
