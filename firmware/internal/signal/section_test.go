package signal

import (
	"math"
	"math/cmplx"
	"testing"
)

func TestSectionShapes(t *testing.T) {
	for _, test := range []struct {
		shape                        Shape
		frequency, quality, decibels float32
		at, want                     float64
	}{
		{LowPass, 1000, math.Sqrt2 / 2, 0, 100, 0},
		{LowPass, 1000, math.Sqrt2 / 2, 0, 1000, -3.01},
		{HighPass, 1000, math.Sqrt2 / 2, 0, 1000, -3.01},
		{HighPass, 1000, math.Sqrt2 / 2, 0, 10000, 0},
		{Bell, 800, 1, 6, 800, 6},
		{Bell, 800, 1, 6, 20000, 0},
		{HighShelf, 3000, math.Sqrt2 / 2, -9, 18000, -9},
		{LowShelf, 200, math.Sqrt2 / 2, 5, 30, 5},
	} {
		var section Section
		section.Set(test.shape.At(test.frequency, test.quality, test.decibels))
		got := gain(test.at, func(sample float32) float32 {
			one := []float32{sample}
			Filter(one, &section)
			return one[0]
		})
		near(t, "a section", got, test.want, 0.1)
		answer := Answer(cmplx.Rect(1, 2*math.Pi*test.at/Rate), []Section{section})
		near(t, "the answer of a section", 20*math.Log10(cmplx.Abs(answer)), test.want, 0.1)
	}
}

// Sections in a cascade must do what each does alone, while they move too.
func TestCascade(t *testing.T) {
	var together, alone [5]Section
	for i := range alone {
		alone[i].Set(Shape(i).At(float32(200*(i+1)), 1, 6))
		together[i] = alone[i]
	}
	for block, frames := range []int{32, 1, 3, 4, 5, 64, 32} {
		samples := hiss(frames)
		want := append([]float32(nil), samples...)
		var all []*Section
		for i := range alone {
			if block%2 == 0 {
				to := Shape(i).At(float32(300*(i+block+1)), 2, -6)
				alone[i].Move(to, frames)
				together[i].Move(to, frames)
			}
			Filter(want, &alone[i])
			all = append(all, &together[i])
		}
		Filter(samples, all...)
		for i := range samples {
			if !same(samples[i], want[i]) {
				t.Fatalf("frame %d of %d: %v, not %v", i, frames, samples[i], want[i])
			}
		}
	}
}

func BenchmarkCascade(b *testing.B) {
	var sections [4]Section
	for i := range sections {
		sections[i].Set(Bell.At(1000, 1, 3))
	}
	samples := make([]float32, 32)
	for range b.N {
		Filter(samples, &sections[0], &sections[1], &sections[2], &sections[3])
	}
}
