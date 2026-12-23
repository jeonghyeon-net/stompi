package neural_amp_modeler

import (
	"math"
	"math/rand/v2"
	"testing"
)

// The kernels must do what these loops do.
func TestKernels(t *testing.T) {
	source := rand.New(rand.NewPCG(1, 2))
	random := func(count int) []float32 {
		input := make([]float32, count)
		for i := range input {
			input[i] = source.Float32()*4 - 2
		}
		return input
	}
	for rows := 1; rows <= 17; rows++ {
		for inputs := 1; inputs <= 9; inputs++ {
			for _, add := range []bool{false, true} {
				const runs, inputStep, carryStep = 3, 10, 19
				outputStep := (rows + 3) &^ 3
				numbers, output, carry := random(1000), random(tile*outputStep), random(tile*carryStep+4)
				at := []int32{int32(source.IntN(500)), int32(source.IntN(500)), int32(source.IntN(500))}
				shape := []run{{4 * inputStep, int32(inputs)}, {4 * inputStep, int32(inputs)}, {4, 1}}
				weights, biases := random(17*3*20), random(20)
				var c0 *float32
				if add {
					c0 = &carry[0]
				}
				want := append([]float32(nil), output...)
				in := 0
				for from := 0; from < rows; from += 8 {
					wide := 8
					if rows-from <= 4 {
						wide = 4
					}
					for row := from; row < min(from+wide, rows); row++ {
						for i := range tile {
							value := biases[row]
							j := in + row - from
							for k, run := range shape {
								for n := range int(run.rows) {
									value += weights[j] * numbers[int(at[k])+i*int(run.stride)/4+n]
									j += wide
								}
							}
							if add {
								value += carry[i*carryStep+row]
							}
							want[i*outputStep+row] = value
						}
					}
					in += wide * (2*inputs + 1)
				}
				multiplyTile(&output[0], outputStep, c0, carryStep, &numbers[0], &at[0], &at[0], &shape[0], runs, &weights[0], &biases[0], rows, nil, nil, false)
				for i := range output {
					if i%outputStep >= rows {
						continue
					}
					if d := math.Abs(float64(output[i] - want[i])); d > 3e-5 {
						t.Fatalf("%d rows, %d inputs, add %v: at %d %g, not %g", rows, inputs, add, i, output[i], want[i])
					}
				}
			}
		}
	}
	for inputs := 1; inputs <= 9; inputs++ {
		numbers, output := random(1000), make([]float32, tile*4)
		at, shape := []int32{3, 400}, []run{{4 * 10, int32(inputs)}, {4, 1}}
		four := (inputs + 3) &^ 3
		weights := random(four + 4)
		clear(weights[inputs:four])
		clear(weights[four+1:])
		dots(&output[0], 4, &numbers[0], &at[0], &shape[0], 2, &weights[0], &[]float32{0.5}[0])
		for i := range tile {
			want := 0.5 + weights[four]*numbers[400+i]
			for n := range inputs {
				want += weights[n] * numbers[3+10*i+n]
			}
			if d := math.Abs(float64(output[4*i] - want)); d > 1e-5 {
				t.Fatalf("dots of %d inputs: at %d %g, not %g", inputs, i, output[4*i], want)
			}
		}
	}
	// a whole layer is its products and activation in turn
	constants := newConstants(0.1)
	for test := range 16 {
		rows, tanh := 1+test%8, test >= 8
		step := (rows + 3) &^ 3
		at, shape := []int32{100, 300, 900}, []run{{int32(4 * step), int32(rows)}, {int32(4 * step), int32(rows)}, {4, 1}}
		inputs := 2*rows + 1
		numbers, carry, weights := random(1100), random(tile*step), random(step*(inputs+1+rows)+4)
		for i := range weights[:len(weights)-4] {
			if i%step >= rows {
				weights[i] = 0
			}
		}
		bias, w1 := random(8), weights[step*inputs:]
		clear(bias[rows:])
		frames, output, wantY := make([]float32, tile*step), make([]float32, tile*step), make([]float32, tile*step)
		sum := random(tile * step)
		wantSum := append([]float32(nil), sum...)
		multiplyTile(&frames[0], step, nil, 0, &numbers[0], &at[0], &at[0], &shape[0], 3, &weights[0], &bias[0], rows, nil, nil, false)
		activate(&frames[0], &wantSum[0], len(frames), constants, tanh)
		one := []run{{int32(4 * step), int32(rows)}}
		multiplyTile(&wantY[0], step, &carry[0], step, &frames[0], new(int32), new(int32), &one[0], 1, &w1[step], &w1[0], rows, nil, nil, false)
		multiplyTile(&output[0], step, &carry[0], step, &numbers[0], &at[0], &at[0], &shape[0], 3, &weights[0], &bias[0], rows, &sum[0], constants, tanh)
		for i := range output {
			if d := math.Abs(float64(output[i]-wantY[i])) + math.Abs(float64(sum[i]-wantSum[i])); i%step < rows && d > 1e-4 {
				t.Fatalf("a layer of %d rows, tanh %v: at %d %g and %g, not %g and %g", rows, tanh, i, output[i], sum[i], wantY[i], wantSum[i])
			}
		}
	}
	for _, tanh := range []bool{false, true} {
		for _, add := range []bool{false, true} {
			frames, sum := random(48), random(48)
			var s0 *float32
			if add {
				s0 = &sum[0]
			}
			wantZ, wantS := append([]float32(nil), frames...), append([]float32(nil), sum...)
			for i, value := range frames {
				if value = max(value, 0.01*value); tanh {
					value = fastTanh(frames[i])
				}
				if wantZ[i] = value; add {
					wantS[i] += value
				}
			}
			activate(&frames[0], s0, len(frames), newConstants(0.01), tanh)
			for i := range frames {
				if d := math.Abs(float64(frames[i]-wantZ[i])) + math.Abs(float64(sum[i]-wantS[i])); d > 1e-6 {
					t.Fatalf("tanh %v, add %v: at %d %g and %g, not %g and %g", tanh, add, i, frames[i], sum[i], wantZ[i], wantS[i])
				}
			}
		}
	}
}

// fastTanh is the rational tanh that NeuralAmpModelerCore uses when its
// plugin turns fast tanh on, as it does, so models sound as they do there.
func fastTanh(sample float32) float32 {
	ax := max(sample, -sample)
	x2 := sample * sample
	y := sample + 0.814642734961073*sample*ax
	return sample * (2.45550750702956 + 2.45550750702956*ax + (0.893229853513558+0.821226666969744*ax)*x2) /
		(2.44506634652299 + (2.44506634652299+x2)*max(y, -y))
}

func TestFastTanh(t *testing.T) {
	for x := float32(-6); x < 6; x += 0.001 {
		if d := math.Abs(float64(fastTanh(x)) - math.Tanh(float64(x))); d > 3e-3 {
			t.Fatalf("fastTanh(%g) is %g off", x, d)
		}
	}
}
