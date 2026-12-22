package signal

import "testing"

// A ring finds what was written into it, wherever its end tears a block.
func TestRing(t *testing.T) {
	const frames = 50
	sound := hiss(4000)
	past := func(i int) float32 {
		if i < 0 {
			return 0
		}
		return sound[i]
	}
	line, smear := NewRing(frames), NewRing(frames)
	smeared := make([]float32, len(sound))
	for at, turn := 0, 0; at+64 <= len(sound); turn++ {
		n := []int{32, 64, 7, 16, 3, 32, 45}[turn%7]
		block := sound[at : at+n]
		line.Write(block)

		tapped := hiss(n)
		line.Tap(tapped, frames, 0.7)
		glided := make([]float32, n)
		from, to := float32(20.25), float32(28.5)
		line.Read(glided, from, to)
		passed := append([]float32(nil), block...)
		smear.Allpass(passed, 64, 0.6)
		for i, dry := range hiss(n) {
			if want := dry + 0.7*past(at+i-frames); !same(tapped[i], want) {
				t.Fatalf("tap: frame %d of %d at %d is %v, not %v", i, n, at, tapped[i], want)
			}
			place := float32(i) - from - (to-from)*float32(i)/float32(n) + 100
			whole := int(place)
			part := place - float32(whole)
			y := [4]float32{}
			for j := range y {
				y[j] = past(at + whole - 101 + j)
			}
			want := y[1] + 0.5*part*(y[2]-y[0]+part*(2*y[0]-5*y[1]+4*y[2]-y[3]+part*(3*(y[1]-y[2])+y[3]-y[0])))
			if d := glided[i] - want; max(d, -d) > 1e-4 {
				t.Fatalf("read: frame %d of %d at %d is %v, not %v", i, n, at, glided[i], want)
			}
			old := float32(0)
			if at+i >= 64 {
				old = smeared[at+i-64]
			}
			smeared[at+i] = block[i] - 0.6*old
			if want := old + 0.6*smeared[at+i]; !same(passed[i], want) {
				t.Fatalf("allpass: frame %d of %d at %d is %v, not %v", i, n, at, passed[i], want)
			}
		}
		at += n
	}
}

func BenchmarkRing(b *testing.B) {
	line, x := NewRing(5000), hiss(32)
	b.Run("read", func(b *testing.B) {
		for b.Loop() {
			line.Read(x, 2000, 2010)
		}
	})
	b.Run("tap", func(b *testing.B) {
		for b.Loop() {
			line.Tap(x, 2000, 0.1)
		}
	})
	b.Run("allpass", func(b *testing.B) {
		for b.Loop() {
			line.Allpass(x, 2000, 0.1)
		}
	})
}
