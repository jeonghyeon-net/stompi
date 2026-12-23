package signal

import "testing"

// A ring finds what was written into it, wherever its end tears a block.
func TestRing(t *testing.T) {
	const frames = 50
	sound := hiss(4000)
	past := func(index int) float32 {
		if index < 0 {
			return 0
		}
		return sound[index]
	}
	line, smear := NewRing(frames), NewRing(frames)
	smeared := make([]float32, len(sound))
	for at, turn := 0, 0; at+64 <= len(sound); turn++ {
		count := []int{32, 64, 7, 16, 3, 32, 45}[turn%7]
		block := sound[at : at+count]
		line.Write(block)

		tapped := hiss(count)
		line.Tap(tapped, frames, 0.7)
		glided := make([]float32, count)
		from, to := float32(20.25), float32(28.5)
		line.Read(glided, from, to)
		passed := append([]float32(nil), block...)
		smear.Allpass(passed, 64, 0.6, 0.9)
		for i, dry := range hiss(count) {
			if want := dry + 0.7*past(at+i-frames); !same(tapped[i], want) {
				t.Fatalf("tap: frame %d of %d at %d is %v, not %v", i, count, at, tapped[i], want)
			}
			place := float32(i) - from - (to-from)*float32(i)/float32(count) + 100
			whole := int(place)
			part := place - float32(whole)
			near := [4]float32{}
			for j := range near {
				near[j] = past(at + whole - 101 + j)
			}
			want := near[1] + 0.5*part*(near[2]-near[0]+part*(2*near[0]-5*near[1]+4*near[2]-near[3]+part*(3*(near[1]-near[2])+near[3]-near[0])))
			if d := glided[i] - want; max(d, -d) > 1e-4 {
				t.Fatalf("read: frame %d of %d at %d is %v, not %v", i, count, at, glided[i], want)
			}
			old := float32(0)
			if at+i >= 64 {
				old = 0.9 * smeared[at+i-64]
			}
			smeared[at+i] = block[i] - 0.6*old
			if want := old + 0.6*smeared[at+i]; !same(passed[i], want) {
				t.Fatalf("allpass: frame %d of %d at %d is %v, not %v", i, count, at, passed[i], want)
			}
		}
		at += count
	}
}

// A turn that goes nowhere is an allpass, and one that goes somewhere has no steps.
func TestRingTurn(t *testing.T) {
	still, turned := NewRing(100), NewRing(100)
	sound := hiss(3200)
	for at := 0; at < len(sound); at += 32 {
		a, b := append([]float32(nil), sound[at:at+32]...), append([]float32(nil), sound[at:at+32]...)
		still.Allpass(a, 100, 0.6, 0.9)
		turned.Turn(b, 100, 0.6, 0.6, 0.9)
		for i := range a {
			if !same(a[i], b[i]) {
				t.Fatalf("frame %d is %v, not %v", at+i, b[i], a[i])
			}
		}
	}
	line, ones := NewRing(100), make([]float32, 32)
	for i := range ones {
		ones[i] = 1
	}
	line.Turn(ones, 100, 0, 0.64, 1)
	for i, v := range ones {
		if want := 0.02 * float32(i+1); !same(v, want) {
			t.Fatalf("frame %d of a turn is %v, not %v", i, v, want)
		}
	}
}

func BenchmarkRing(b *testing.B) {
	line, samples := NewRing(5000), hiss(32)
	b.Run("read", func(b *testing.B) {
		for b.Loop() {
			line.Read(samples, 2000, 2010)
		}
	})
	b.Run("tap", func(b *testing.B) {
		for b.Loop() {
			line.Tap(samples, 2000, 0.1)
		}
	})
	b.Run("allpass", func(b *testing.B) {
		for b.Loop() {
			line.Allpass(samples, 2000, 0.1, 0.9)
		}
	})
}
