package neural_amp_modeler

import (
	"math"
	"math/rand/v2"
	"testing"
)

// The kernels must do what these loops do.
func TestKernels(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	random := func(n int) []float32 {
		x := make([]float32, n)
		for i := range x {
			x[i] = r.Float32()*4 - 2
		}
		return x
	}
	for rows := 1; rows <= 17; rows++ {
		for inputs := 1; inputs <= 9; inputs++ {
			for _, add := range []bool{false, true} {
				const runs, xs, cs = 3, 10, 19
				ys := (rows + 3) &^ 3
				f, y, c := random(1000), random(tile*ys), random(tile*cs+4)
				at := []int32{int32(r.IntN(500)), int32(r.IntN(500)), int32(r.IntN(500))}
				shape := []run{{4 * xs, int32(inputs)}, {4 * xs, int32(inputs)}, {4, 1}}
				w, b := random(17*3*20), random(20)
				var c0 *float32
				if add {
					c0 = &c[0]
				}
				want := append([]float32(nil), y...)
				in := 0
				for from := 0; from < rows; from += 8 {
					wide := 8
					if rows-from <= 4 {
						wide = 4
					}
					for row := from; row < min(from+wide, rows); row++ {
						for i := range tile {
							v := b[row]
							j := in + row - from
							for k, s := range shape {
								for n := range int(s.n) {
									v += w[j] * f[int(at[k])+i*int(s.stride)/4+n]
									j += wide
								}
							}
							if add {
								v += c[i*cs+row]
							}
							want[i*ys+row] = v
						}
					}
					in += wide * (2*inputs + 1)
				}
				gemm(&y[0], ys, c0, cs, &f[0], &at[0], &at[0], &shape[0], runs, &w[0], &b[0], rows, nil, 0)
				for i := range y {
					if i%ys >= rows {
						continue
					}
					if d := math.Abs(float64(y[i] - want[i])); d > 3e-5 {
						t.Fatalf("%d rows, %d inputs, add %v: at %d %g, not %g", rows, inputs, add, i, y[i], want[i])
					}
				}
			}
		}
	}
	for inputs := 1; inputs <= 9; inputs++ {
		f, y := random(1000), make([]float32, tile*4)
		at, shape := []int32{3, 400}, []run{{4 * 10, int32(inputs)}, {4, 1}}
		four := (inputs + 3) &^ 3
		w := random(four + 4)
		clear(w[inputs:four])
		clear(w[four+1:])
		dots(&y[0], 4, &f[0], &at[0], &shape[0], 2, &w[0], &[]float32{0.5}[0])
		for i := range tile {
			want := 0.5 + w[four]*f[400+i]
			for n := range inputs {
				want += w[n] * f[3+10*i+n]
			}
			if d := math.Abs(float64(y[4*i] - want)); d > 1e-5 {
				t.Fatalf("dots of %d inputs: at %d %g, not %g", inputs, i, y[4*i], want)
			}
		}
	}
	// a whole layer is its products and activation in turn
	for rows := 1; rows <= 8; rows++ {
		step := (rows + 3) &^ 3
		at, shape := []int32{100, 300, 900}, []run{{int32(4 * step), int32(rows)}, {int32(4 * step), int32(rows)}, {4, 1}}
		inputs := 2*rows + 1
		f, c, w := random(1100), random(tile*step), random(step*(inputs+1+rows)+4)
		for i := range w[:len(w)-4] {
			if i%step >= rows {
				w[i] = 0
			}
		}
		bias, w1 := random(8), w[step*inputs:]
		clear(bias[rows:])
		z, y, wantY := make([]float32, tile*step), make([]float32, tile*step), make([]float32, tile*step)
		sum := random(tile * step)
		wantSum := append([]float32(nil), sum...)
		gemm(&z[0], step, nil, 0, &f[0], &at[0], &at[0], &shape[0], 3, &w[0], &bias[0], rows, nil, 0)
		activate(&z[0], &wantSum[0], len(z), newConstants(0.1), false)
		one := []run{{int32(4 * step), int32(rows)}}
		gemm(&wantY[0], step, &c[0], step, &z[0], new(int32), new(int32), &one[0], 1, &w1[step], &w1[0], rows, nil, 0)
		gemm(&y[0], step, &c[0], step, &f[0], &at[0], &at[0], &shape[0], 3, &w[0], &bias[0], rows, &sum[0], 0.1)
		for i := range y {
			if d := math.Abs(float64(y[i]-wantY[i])) + math.Abs(float64(sum[i]-wantSum[i])); i%step < rows && d > 1e-4 {
				t.Fatalf("a layer of %d rows: at %d %g and %g, not %g and %g", rows, i, y[i], sum[i], wantY[i], wantSum[i])
			}
		}
	}
	for _, tanh := range []bool{false, true} {
		for _, add := range []bool{false, true} {
			z, s := random(48), random(48)
			var s0 *float32
			if add {
				s0 = &s[0]
			}
			wantZ, wantS := append([]float32(nil), z...), append([]float32(nil), s...)
			for i, v := range z {
				if v = max(v, 0.01*v); tanh {
					v = fastTanh(z[i])
				}
				if wantZ[i] = v; add {
					wantS[i] += v
				}
			}
			activate(&z[0], s0, len(z), newConstants(0.01), tanh)
			for i := range z {
				if d := math.Abs(float64(z[i]-wantZ[i])) + math.Abs(float64(s[i]-wantS[i])); d > 1e-6 {
					t.Fatalf("tanh %v, add %v: at %d %g and %g, not %g and %g", tanh, add, i, z[i], s[i], wantZ[i], wantS[i])
				}
			}
		}
	}
}

// fastTanh is the rational tanh that NeuralAmpModelerCore uses when its
// plugin turns fast tanh on, as it does, so models sound as they do there.
func fastTanh(x float32) float32 {
	ax := max(x, -x)
	x2 := x * x
	y := x + 0.814642734961073*x*ax
	return x * (2.45550750702956 + 2.45550750702956*ax + (0.893229853513558+0.821226666969744*ax)*x2) /
		(2.44506634652299 + (2.44506634652299+x2)*max(y, -y))
}

func TestFastTanh(t *testing.T) {
	for x := float32(-6); x < 6; x += 0.001 {
		if d := math.Abs(float64(fastTanh(x)) - math.Tanh(float64(x))); d > 3e-3 {
			t.Fatalf("fastTanh(%g) is %g off", x, d)
		}
	}
}
