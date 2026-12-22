package signal

import "testing"

// chain is what the kernels do, a frame and a section at a time.
type chain [4]float32

func (c *chain) run(sections [][2]float32, side int, x float32) float32 {
	for i, a := range sections {
		y := a[side]*x + c[i]
		c[i] = x - a[side]*y
		x = y
	}
	return x
}

func TestQuadAsPlain(t *testing.T) {
	var quad Quad
	var up, up2, down, down2 [2]chain
	double := func(x []float32, sections [][2]float32, chains *[2]chain) (out []float32) {
		for _, v := range x {
			out = append(out, chains[0].run(sections, 0, v), chains[1].run(sections, 1, v))
		}
		return out
	}
	halve := func(x []float32, sections [][2]float32, chains *[2]chain) (out []float32) {
		for i := 0; i < len(x); i += 2 {
			out = append(out, 0.5*(chains[0].run(sections, 0, x[i+1])+chains[1].run(sections, 1, x[i])))
		}
		return out
	}
	for _, frames := range []int{32, 1, 7, 256} {
		x := hiss(frames)
		four := make([]float32, 4*frames)
		quad.Up(four, x)
		want := double(double(x, wide[:], &up), narrow[:], &up2)
		for i := range four {
			if !same(four[i], want[i]) {
				t.Fatalf("up, %d frames: frame %d is %v, not %v", frames, i, four[i], want[i])
			}
		}
		quad.Down(x, four)
		want = halve(halve(want, narrow[:], &down2), wide[:], &down)
		for i := range x {
			if !same(x[i], want[i]) {
				t.Fatalf("down, %d frames: frame %d is %v, not %v", frames, i, x[i], want[i])
			}
		}
	}
}
