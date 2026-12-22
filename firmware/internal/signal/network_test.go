package signal

import "testing"

func TestNetworkAsPlain(t *testing.T) {
	sound := hiss(8*32 + 64)
	kernel := Network{Damp: 0.4, Split: 0.05, Level: 0.7, Louder: 0.01}
	for c := range kernel.Gain {
		kernel.Gain[c], kernel.Lows[c] = 0.1*float32(c+1), 0.02*float32(c)
	}
	plain := kernel
	for _, count := range []int{32, 32, 7, 16, 3} {
		var lines, want [8][32]float32
		for c := range lines {
			copy(lines[c][:], sound[32*c:])
		}
		want = lines
		left, right := append([]float32(nil), sound[256:][:count]...), append([]float32(nil), sound[288:][:count]...)
		plainLeft, plainRight := append([]float32(nil), left...), append([]float32(nil), right...)
		kernel.Mix(&lines, left, right)
		plain.mix(&want, plainLeft, plainRight, 0)
		for i := range left {
			if !same(left[i], plainLeft[i]) || !same(right[i], plainRight[i]) {
				t.Fatalf("frame %d of %d is %v and %v, not %v and %v", i, count, left[i], right[i], plainLeft[i], plainRight[i])
			}
			for c := range lines {
				if !same(lines[c][i], want[c][i]) {
					t.Fatalf("frame %d of %d in line %d is %v, not %v", i, count, c, lines[c][i], want[c][i])
				}
			}
		}
	}
}
