package nam

// tile is the frames that the kernels take at a time: a block is rounded up
// to it, into room that the next block writes over.
const tile = 16

// constants holds the slope of a leaky ReLU and the constants of fastTanh,
// for the kernel that applies them.
type constants [8]float32

func newConstants(slope float32) *constants {
	return &constants{slope, 2.45550750702956, 0.893229853513558, 0.821226666969744, 2.44506634652299, 0.814642734961073}
}

// fastTanh is the rational tanh that NeuralAmpModelerCore uses when its
// plugin turns fast tanh on, as it does, so models sound as they do there.
func fastTanh(x float32) float32 {
	ax := abs(x)
	x2 := x * x
	return x * (2.45550750702956 + 2.45550750702956*ax + (0.893229853513558+0.821226666969744*ax)*x2) /
		(2.44506634652299 + (2.44506634652299+x2)*abs(x+0.814642734961073*x*ax))
}

func abs(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}

// mulGo is what the kernel gemm does: rows in groups of four, each
// f[y+r*ys+t] = b[r] + Σ w·f[a+src[j]+t], plus f[c+r*cs+t] when c >= 0.
// The weights of a group go source by source, four rows at a time.
func mulGo(f []float32, y, ys, c, cs, a int, src []int, w, b []float32, groups, tiles int) {
	for g := range groups {
		for i := range 4 {
			r := g*4 + i
			for t := range tiles * tile {
				acc := b[r]
				for j, s := range src {
					acc += w[(g*len(src)+j)*4+i] * f[a+s+t]
				}
				if c >= 0 {
					acc += f[c+r*cs+t]
				}
				f[y+r*ys+t] = acc
			}
		}
	}
}

// activateGo is what the kernel activate does: a leaky ReLU, as
// max(x, slope·x) for slopes from 0 to 1, or fastTanh on rows of z, which
// it then adds to the rows of s when s >= 0.
func activateGo(f []float32, z, zs, s, ss, rows, tiles int, tanh bool, k *constants) {
	for r := range rows {
		for t := range tiles * tile {
			v := f[z+r*zs+t]
			if tanh {
				v = fastTanh(v)
			} else {
				v = max(v, k[0]*v)
			}
			f[z+r*zs+t] = v
			if s >= 0 {
				f[s+r*ss+t] += v
			}
		}
	}
}
