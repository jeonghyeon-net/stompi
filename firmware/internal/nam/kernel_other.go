//go:build !arm64 || purego

package nam

func mul(f []float32, y, ys, c, cs, a int, src []int, w, b []float32, groups, tiles int) {
	mulGo(f, y, ys, c, cs, a, src, w, b, groups, tiles)
}

func act(f []float32, z, zs, s, ss, rows, tiles int, tanh bool, k *constants) {
	activateGo(f, z, zs, s, ss, rows, tiles, tanh, k)
}
