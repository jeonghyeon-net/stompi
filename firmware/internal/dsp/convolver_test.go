package dsp

import (
	"math"
	"math/rand/v2"
	"strconv"
	"testing"
	"time"
)

func direct(x, h []float32) []float64 {
	y := make([]float64, len(x))
	for n := range y {
		for k := 0; k < len(h) && k <= n; k++ {
			y[n] += float64(h[k]) * float64(x[n-k])
		}
	}
	return y
}

func noise(r *rand.Rand, n int, decay float64) []float32 {
	x := make([]float32, n)
	for i := range x {
		x[i] = float32((r.Float64()*2 - 1) * math.Exp(-float64(i)/decay))
	}
	return x
}

func TestConvolver(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8))
	for _, block := range []int{32, 64, 128} {
		for _, taps := range []int{1, 31, 64, 65, 1000, 4096, 5000} {
			h := noise(r, taps, float64(taps)/3+1)
			x := noise(r, 12000, 1e9)
			want := direct(x, h)
			// a block at a time, and in pieces of any length
			for _, pieces := range []bool{false, true} {
				c := NewConvolver(h, block)
				y := append([]float32(nil), x...)
				for at := 0; at < len(y); {
					n := block
					if pieces {
						n = 1 + r.IntN(3*block)
					}
					n = min(n, len(y)-at)
					c.Process(y[at : at+n])
					at += n
				}
				var worst, most float64
				for i, v := range want {
					worst = max(worst, math.Abs(float64(y[i])-v))
					most = max(most, math.Abs(v))
				}
				t.Logf("block %d, %d taps, pieces %v: %.1e", block, taps, pieces, worst/most)
				if worst/most > 1e-5 {
					t.Errorf("block %d, %d taps, pieces %v: off by %.1e of the peak", block, taps, pieces, worst/most)
				}
			}
		}
	}
}

func TestMultiplyAdd(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 10))
	const n, parts = 128, 5
	x, h, acc := noise(r, n*parts, 1e9), noise(r, n*parts, 1e9), noise(r, n, 1e9)
	want := append([]float32(nil), acc...)
	for p := range parts {
		for k := range n / 2 {
			re, im := place(k)
			a, b := complex(x[p*n+re], x[p*n+im]), complex(h[p*n+re], h[p*n+im])
			v := complex(want[re], want[im]) + a*b
			want[re], want[im] = real(v), imag(v)
		}
	}
	multiplyAdd(acc, x, h, parts)
	for i := range acc {
		if math.Abs(float64(acc[i]-want[i])) > 1e-5 {
			t.Fatalf("%d: %v, want %v", i, acc[i], want[i])
		}
	}
}

func TestConvolverAllocs(t *testing.T) {
	c := NewConvolver(make([]float32, 4096), 64)
	x := make([]float32, 64)
	if n := testing.AllocsPerRun(100, func() { c.Process(x) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

// BenchmarkConvolver measures a block of 64 frames, against 1333 µs.
func BenchmarkConvolver(b *testing.B) {
	for _, taps := range []int{1024, 2048, 4096, 8192, 16384} {
		b.Run(strconv.Itoa(taps), func(b *testing.B) {
			c := NewConvolver(noise(rand.New(rand.NewPCG(1, 1)), taps, 1000), 64)
			x := make([]float32, 64)
			start := time.Now()
			for b.Loop() {
				c.Process(x)
			}
			b.ReportMetric(100*float64(time.Since(start))/float64(b.N)/float64(1333*time.Microsecond), "%block")
		})
	}
}
