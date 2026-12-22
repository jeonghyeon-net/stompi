package signal

import "testing"

func TestSwingAsPlain(t *testing.T) {
	kernel := make([]Modes, 3)
	for i := range kernel {
		for j := range kernel[i].Turn {
			kernel[i].Turn[j], kernel[i].Fall[j], kernel[i].Gain[j] = 2*Sine(0.01*float32(16*i+j)), -0.99, float32(j+1)
		}
	}
	plain := append([]Modes(nil), kernel...)
	for _, count := range []int{8, 9, 1, 8} {
		heard, want := make([][4]float32, count), make([][4]float32, count)
		Swing(kernel, heard, hiss(count))
		swingPlain(plain, want, hiss(count))
		for i := range heard {
			for j, v := range heard[i] {
				if !same(v/100, want[i][j]/100) {
					t.Fatalf("frame %d of %d is %v, not %v", i, count, heard[i], want[i])
				}
			}
		}
	}
}
