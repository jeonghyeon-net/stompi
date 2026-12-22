package signal

import "testing"

// chain is what the kernels do, a frame and a section at a time.
type chain [4]float32

func (c *chain) run(sections [][2]float32, side int, sample float32) float32 {
	for i, coefficients := range sections {
		y := coefficients[side]*sample + c[i]
		c[i] = sample - coefficients[side]*y
		sample = y
	}
	return sample
}

func TestQuadAsPlain(t *testing.T) {
	var quad Quad
	var up, up2, down, down2 [2]chain
	double := func(samples []float32, sections [][2]float32, chains *[2]chain) (out []float32) {
		for _, v := range samples {
			out = append(out, chains[0].run(sections, 0, v), chains[1].run(sections, 1, v))
		}
		return out
	}
	halve := func(samples []float32, sections [][2]float32, chains *[2]chain) (out []float32) {
		for i := 0; i < len(samples); i += 2 {
			out = append(out, 0.5*(chains[0].run(sections, 0, samples[i+1])+chains[1].run(sections, 1, samples[i])))
		}
		return out
	}
	for _, frames := range []int{32, 1, 7, 256} {
		samples := hiss(frames)
		four := make([]float32, 4*frames)
		quad.Up(four, samples)
		want := double(double(samples, wide[:], &up), narrow[:], &up2)
		for i := range four {
			if !same(four[i], want[i]) {
				t.Fatalf("up, %d frames: frame %d is %v, not %v", frames, i, four[i], want[i])
			}
		}
		quad.Down(samples, four)
		want = halve(halve(want, narrow[:], &down2), wide[:], &down)
		for i := range samples {
			if !same(samples[i], want[i]) {
				t.Fatalf("down, %d frames: frame %d is %v, not %v", frames, i, samples[i], want[i])
			}
		}
	}
}
