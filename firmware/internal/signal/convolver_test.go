package signal

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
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
	x := noise(r, 40000, 1e9)
	for _, taps := range []int{1, 31, 128, 129, 1000, 5000, 30000} {
		h := noise(r, taps, float64(taps)/3+1)
		want := direct(x[:20000], h)
		var first []float32
		for _, frames := range []int{16, 32, 64, 256, 0} { // 0 is any number
			c := NewConvolver(NewPlan(0, len(h)).Prepare(h))
			y := append([]float32(nil), x...)
			for at := 0; at < len(y); {
				n := frames
				if n == 0 {
					n = 1 + r.IntN(200)
				}
				n = min(n, len(y)-at)
				c.Process(y[at : at+n])
				at += n
			}
			if first == nil {
				first = y
			} else if !slices.Equal(first, y) {
				t.Errorf("%d taps: blocks of %d frames come out otherwise than of 16", taps, frames)
			}
		}
		var worst, most float64
		for i, v := range want {
			worst = max(worst, math.Abs(float64(first[i])-v))
			most = max(most, math.Abs(v))
		}
		t.Logf("%d taps: %.1e", taps, worst/most)
		if worst/most > 2e-6 {
			t.Errorf("%d taps: off by %.1e of the peak", taps, worst/most)
		}
	}
}

// A response that changes, to a shorter or a longer one, must not click, and must
// be in full use once the past from before has rung out. Its room follows.
func TestConvolverUse(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 8))
	a, b := noise(r, 20000, 5000), noise(r, 60000, 9000)
	const turn, rounds = 100000, 4
	x := make([]float32, turn*rounds)
	for i := range x {
		x[i] = float32(math.Sin(float64(i) * 0.02))
	}
	only := func(h []float32) []float32 {
		y := slices.Clone(x)
		NewConvolver(NewPlan(0, len(h)).Prepare(h)).Process(y)
		return y
	}
	step := func(x []float32) (most float64) {
		for i := 40000; i < len(x); i++ {
			most = max(most, math.Abs(float64(x[i]-x[i-1])))
		}
		return most
	}
	plan := NewPlan(0, 60000)
	responses, want := [2]*Response{plan.Prepare(a), plan.Prepare(b)}, [2][]float32{only(a), only(b)}
	c, y := NewConvolver(responses[0]), slices.Clone(x)
	for round := range rounds {
		now := round % 2
		if round > 0 {
			c.Use(responses[now], responses[now].Past(responses[1-now]))
		}
		c.Process(y[round*turn:][:turn])
		for i := (round+1)*turn - 1000; i < (round+1)*turn; i++ {
			if d := math.Abs(float64(y[i] - want[now][i])); d > 1e-3 {
				t.Fatalf("round %d is off by %g", round, d)
			}
		}
		for i, l := range c.levels {
			if s := responses[now].sizes[i]; l.size != s || len(l.past) != 2*s.n*s.parts {
				t.Errorf("round %d: %v for %v, %d numbers", round, l.size, s, len(l.past))
			}
		}
	}
	if s, normal := step(y), max(step(want[0]), step(want[1])); s > 3*normal { // the parts fade one after the other
		t.Errorf("a step of %.3g, against %.3g", s, normal)
	}
	if responses[0].sizes[len(plan.sizes)-1].parts >= responses[1].sizes[len(plan.sizes)-1].parts {
		t.Error("the shorter one takes as much room")
	}
}

func TestKernels(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 10))
	const blocks, room, parts, at = 3, 7, 5, 4
	x, h := noise(r, blocks*room*32, 1e9), noise(r, blocks*parts*32, 1e9)
	sum := make([]float32, blocks*32)
	multiply(&sum[0], &x[0], &h[0], blocks, room, at, parts)
	for b := range blocks {
		for k := range 16 {
			re, im := place(k)
			var want complex64
			for p := range parts {
				i, j := (b*room+(at+p)%room)*32, (b*parts+p)*32
				want += complex(x[i+re], x[i+im]) * complex(h[j+re], h[j+im])
			}
			if d := complex(sum[b*32+re], sum[b*32+im]) - want; math.Abs(float64(real(d)))+math.Abs(float64(imag(d))) > 1e-5 {
				t.Fatalf("block %d bin %d: off by %v", b, k, d)
			}
		}
	}
	for _, n := range []int{4, 16, 44} {
		var want float32
		for i := range n {
			want += x[i] * h[i]
		}
		if d := dot(&x[0], &h[0], n) - want; d > 1e-5 || d < -1e-5 {
			t.Errorf("dot of %d is %g off", n, d)
		}
	}
}

func TestConvolverAllocs(t *testing.T) {
	c := NewConvolver(NewPlan(0, 4096).Prepare(make([]float32, 4096)))
	x := make([]float32, 64)
	if n := testing.AllocsPerRun(100, func() { c.Process(x) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

// BenchmarkConvolver measures the mean and the worst block, against the time
// that it lasts. The worst of each place in the longest partition is the least
// of a few rounds, without what else the machine does.
func BenchmarkConvolver(b *testing.B) {
	for _, seconds := range []float64{0.04, 0.3, 1, 3, 10} {
		for _, frames := range []int{16, 32, 64} {
			b.Run(fmt.Sprintf("%gs/%d", seconds, frames), func(b *testing.B) {
				h := noise(rand.New(rand.NewPCG(1, 1)), int(seconds*Rate), 1e5)
				c := NewConvolver(NewPlan(0, len(h)).Prepare(h))
				x := make([]float32, frames)
				times := make([]time.Duration, largest/frames)
				for i := range times {
					times[i] = time.Hour
				}
				for range 8 {
					for i := range times {
						start := time.Now()
						c.Process(x)
						times[i] = min(times[i], time.Since(start))
					}
				}
				for b.Loop() {
					c.Process(x)
				}
				lasts := float64(frames) / Rate * 1e9
				var sum time.Duration
				for _, t := range times {
					sum += t
				}
				b.ReportMetric(100*float64(b.Elapsed())/float64(b.N)/lasts, "%block")
				b.ReportMetric(float64(slices.Max(times))*float64(len(times))/float64(sum), "worst/mean")
			})
		}
	}
}
