package signal

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

func direct(samples, response []float32) []float64 {
	output := make([]float64, len(samples))
	for n := range output {
		for k := 0; k < len(response) && k <= n; k++ {
			output[n] += float64(response[k]) * float64(samples[n-k])
		}
	}
	return output
}

func noise(random *rand.Rand, count int, decay float64) []float32 {
	samples := make([]float32, count)
	for i := range samples {
		samples[i] = float32((random.Float64()*2 - 1) * math.Exp(-float64(i)/decay))
	}
	return samples
}

func TestConvolver(t *testing.T) {
	random := rand.New(rand.NewPCG(7, 8))
	samples := noise(random, 40000, 1e9)
	for _, taps := range []int{1, 31, 128, 129, 1000, 5000, 30000} {
		response := noise(random, taps, float64(taps)/3+1)
		want := direct(samples[:20000], response)
		var first []float32
		for _, frames := range []int{16, 32, 64, 256, 0} { // 0 is any number
			convolver := NewConvolver(NewPlan(0, len(response)).Prepare(response))
			output := append([]float32(nil), samples...)
			for at := 0; at < len(output); {
				count := frames
				if count == 0 {
					count = 1 + random.IntN(200)
				}
				count = min(count, len(output)-at)
				convolver.Process(output[at : at+count])
				at += count
			}
			if first == nil {
				first = output
			} else if !slices.Equal(first, output) {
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
	random := rand.New(rand.NewPCG(1, 8))
	first, second := noise(random, 20000, 5000), noise(random, 60000, 9000)
	const turn, rounds = 100000, 4
	samples := make([]float32, turn*rounds)
	for i := range samples {
		samples[i] = float32(math.Sin(float64(i) * 0.02))
	}
	only := func(response []float32) []float32 {
		output := slices.Clone(samples)
		NewConvolver(NewPlan(0, len(response)).Prepare(response)).Process(output)
		return output
	}
	step := func(values []float32) (most float64) {
		for i := 40000; i < len(values); i++ {
			most = max(most, math.Abs(float64(values[i]-values[i-1])))
		}
		return most
	}
	plan := NewPlan(0, 60000)
	responses, want := [2]*Response{plan.Prepare(first), plan.Prepare(second)}, [2][]float32{only(first), only(second)}
	convolver, output := NewConvolver(responses[0]), slices.Clone(samples)
	for round := range rounds {
		now := round % 2
		if round > 0 {
			convolver.Use(responses[now], responses[now].Past(responses[1-now]))
		}
		convolver.Process(output[round*turn:][:turn])
		for i := (round+1)*turn - 1000; i < (round+1)*turn; i++ {
			if d := math.Abs(float64(output[i] - want[now][i])); d > 1e-3 {
				t.Fatalf("round %d is off by %g", round, d)
			}
		}
		for i, level := range convolver.levels {
			if size := responses[now].sizes[i]; level.size != size || len(level.past) != 2*size.length*size.parts {
				t.Errorf("round %d: %v for %v, %d numbers", round, level.size, size, len(level.past))
			}
		}
	}
	if s, normal := step(output), max(step(want[0]), step(want[1])); s > 3*normal { // the parts fade one after the other
		t.Errorf("a step of %.3g, against %.3g", s, normal)
	}
	if responses[0].sizes[len(plan.sizes)-1].parts >= responses[1].sizes[len(plan.sizes)-1].parts {
		t.Error("the shorter one takes as much room")
	}
}

func TestKernels(t *testing.T) {
	random := rand.New(rand.NewPCG(9, 10))
	const blocks, room, parts, at = 3, 7, 5, 4
	samples, response := noise(random, blocks*room*32, 1e9), noise(random, blocks*parts*32, 1e9)
	sum := make([]float32, blocks*32)
	multiply(&sum[0], &samples[0], &response[0], blocks, room, at, parts)
	for b := range blocks {
		for k := range 16 {
			realPlace, imaginaryPlace := place(k)
			var want complex64
			for p := range parts {
				i, j := (b*room+(at+p)%room)*32, (b*parts+p)*32
				want += complex(samples[i+realPlace], samples[i+imaginaryPlace]) * complex(response[j+realPlace], response[j+imaginaryPlace])
			}
			if difference := complex(sum[b*32+realPlace], sum[b*32+imaginaryPlace]) - want; math.Abs(float64(real(difference)))+math.Abs(float64(imag(difference))) > 1e-5 {
				t.Fatalf("block %d bin %d: off by %v", b, k, difference)
			}
		}
	}
	for _, count := range []int{4, 16, 44} {
		var want float32
		for i := range count {
			want += samples[i] * response[i]
		}
		if d := dot(&samples[0], &response[0], count) - want; d > 1e-5 || d < -1e-5 {
			t.Errorf("dot of %d is %g off", count, d)
		}
	}
}

func TestConvolverAllocations(t *testing.T) {
	convolver := NewConvolver(NewPlan(0, 4096).Prepare(make([]float32, 4096)))
	samples := make([]float32, 64)
	if n := testing.AllocsPerRun(100, func() { convolver.Process(samples) }); n != 0 {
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
				response := noise(rand.New(rand.NewPCG(1, 1)), int(seconds*Rate), 1e5)
				convolver := NewConvolver(NewPlan(0, len(response)).Prepare(response))
				samples := make([]float32, frames)
				times := make([]time.Duration, largest/frames)
				for i := range times {
					times[i] = time.Hour
				}
				for range 8 {
					for i := range times {
						start := time.Now()
						convolver.Process(samples)
						times[i] = min(times[i], time.Since(start))
					}
				}
				for b.Loop() {
					convolver.Process(samples)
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
