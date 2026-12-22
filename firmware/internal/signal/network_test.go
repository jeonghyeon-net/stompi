package signal

import "testing"

func TestNetworkAsPlain(t *testing.T) {
	sound := hiss(8*32 + 64)
	kernel := Network{Damp: 0.4, Split: 0.05, Level: 0.7, Louder: 0.01}
	for c := range kernel.Gain {
		kernel.Gain[c], kernel.Lows[c] = 0.1*float32(c+1), 0.02*float32(c)
	}
	plain := kernel
	for _, n := range []int{32, 32, 7, 16, 3} {
		var y, want [8][32]float32
		for c := range y {
			copy(y[c][:], sound[32*c:])
		}
		want = y
		l, r := append([]float32(nil), sound[256:][:n]...), append([]float32(nil), sound[288:][:n]...)
		left, right := append([]float32(nil), l...), append([]float32(nil), r...)
		kernel.Mix(&y, l, r)
		plain.mix(&want, left, right, 0)
		for i := range l {
			if !same(l[i], left[i]) || !same(r[i], right[i]) {
				t.Fatalf("frame %d of %d is %v and %v, not %v and %v", i, n, l[i], r[i], left[i], right[i])
			}
			for c := range y {
				if !same(y[c][i], want[c][i]) {
					t.Fatalf("frame %d of %d in line %d is %v, not %v", i, n, c, y[c][i], want[c][i])
				}
			}
		}
	}
}
