package nam

import (
	"math"
	"math/rand/v2"
	"testing"
)

// The kernels must do what their Go versions do.
func TestKernels(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	fill := func(x []float32) {
		for i := range x {
			x[i] = r.Float32()*4 - 2
		}
	}
	for _, groups := range []int{1, 2, 3} {
		for _, sources := range []int{1, 5, 49} {
			for _, add := range []bool{false, true} {
				const ys, cs, tiles = 100, 90, 4
				f := make([]float32, 4000)
				fill(f)
				src := make([]int, sources)
				for j := range src {
					src[j] = r.IntN(200) - 100
				}
				w := make([]float32, groups*sources*4)
				b := make([]float32, groups*4)
				fill(w)
				fill(b)
				c := -1
				if add {
					c = 2700
				}
				g := append([]float32(nil), f...)
				mul(f, 1500, ys, c, cs, 300, src, w, b, groups, tiles)
				mulGo(g, 1500, ys, c, cs, 300, src, w, b, groups, tiles)
				for i := range f {
					if d := math.Abs(float64(f[i] - g[i])); d > 1e-5 {
						t.Fatalf("groups %d sources %d add %v: at %d %g, not %g", groups, sources, add, i, f[i], g[i])
					}
				}
			}
		}
	}
	for _, tanh := range []bool{false, true} {
		for _, sum := range []int{-1, 3000} {
			f := make([]float32, 4000)
			for i := range f {
				f[i] = float32(r.NormFloat64() * 3)
			}
			g := append([]float32(nil), f...)
			k := newConstants(0.01)
			act(f, 100, 300, sum, 200, 3, 2, tanh, k)
			activateGo(g, 100, 300, sum, 200, 3, 2, tanh, k)
			for i := range f {
				if d := math.Abs(float64(f[i] - g[i])); d > 1e-6 {
					t.Fatalf("tanh %v: at %d %g, not %g", tanh, i, f[i], g[i])
				}
			}
		}
	}
}

func TestFastTanh(t *testing.T) {
	for x := float32(-6); x < 6; x += 0.001 {
		if d := math.Abs(float64(fastTanh(x)) - math.Tanh(float64(x))); d > 3e-3 {
			t.Fatalf("fastTanh(%g) is %g off", x, d)
		}
	}
}
