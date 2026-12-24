package circuit

import (
	"math"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func BenchmarkBuckets(b *testing.B) {
	in := make([]float32, 32)
	for i := range in {
		in[i] = float32(math.Sin(2 * math.Pi * float64(i) / 32))
	}
	for name, hertz := range map[string]float32{"slow": 12e3, "fast": 100e3} {
		b.Run(name, func(b *testing.B) {
			clock, block := make([]float32, 32), make([]float32, 32)
			for i := range clock {
				clock[i] = hertz
			}
			buckets := NewBuckets(Buckets1024, 1000, hertz)
			for range b.N {
				buckets.Play(block, clock)
				copy(block, in)
				buckets.Record(block)
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/32, "ns/frame")
		})
	}
	b.Run("compander", func(b *testing.B) {
		block := make([]float32, 32)
		first, second := NewCompander(0.7, 7, 0.01), NewCompander(0.7, 7, 0.01)
		for range b.N {
			copy(block, in)
			first.Compress(block)
			second.Expand(block)
		}
		b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/32, "ns/frame")
	})
	_ = signal.Rate
}
