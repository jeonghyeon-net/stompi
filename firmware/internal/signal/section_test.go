package signal

import (
	"math"
	"testing"
)

func TestSectionShapes(t *testing.T) {
	for _, c := range []struct {
		shape           Shape
		hz, q, decibels float32
		at, want        float64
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
		var s Section
		s.Set(c.shape.At(c.hz, c.q, c.decibels))
		got := gain(c.at, func(x float32) float32 {
			one := []float32{x}
			Filter(one, &s)
			return one[0]
		})
		near(t, "a section", got, c.want, 0.1)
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
		x := hiss(frames)
		want := append([]float32(nil), x...)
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
		Filter(x, all...)
		for i := range x {
			if !same(x[i], want[i]) {
				t.Fatalf("frame %d of %d: %v, not %v", i, frames, x[i], want[i])
			}
		}
	}
}

func BenchmarkCascade(b *testing.B) {
	var s [4]Section
	for i := range s {
		s[i].Set(Bell.At(1000, 1, 3))
	}
	x := make([]float32, 32)
	for range b.N {
		Filter(x, &s[0], &s[1], &s[2], &s[3])
	}
}
