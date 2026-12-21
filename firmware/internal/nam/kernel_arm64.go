//go:build !purego

package nam

//go:noescape
func gemm(y *float32, ys int, c *float32, cs int, a *float32, src *int, sources int, w, b *float32, groups, tiles int)

//go:noescape
func activate(z *float32, zs int, s *float32, ss int, rows, tiles int, k *constants, tanh bool)

func mul(f []float32, y, ys, c, cs, a int, src []int, w, b []float32, groups, tiles int) {
	var add *float32
	if c >= 0 {
		add = &f[c]
	}
	gemm(&f[y], ys, add, cs, &f[a], &src[0], len(src), &w[0], &b[0], groups, tiles)
}

func act(f []float32, z, zs, s, ss, rows, tiles int, tanh bool, k *constants) {
	var sum *float32
	if s >= 0 {
		sum = &f[s]
	}
	activate(&f[z], zs, sum, ss, rows, tiles, k, tanh)
}
