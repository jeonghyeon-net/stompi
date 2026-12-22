package signal

import (
	"math"
	"testing"
)

// The kernel plays each band as the formulas do.
func TestOctavesAsPlain(t *testing.T) {
	type band struct {
		pole, gain, first, second complex128
		slow, side                float64
	}
	var o Octaves
	var plain []band
	for i := range 11 {
		pole := complex(0.99*math.Cos(0.1*float64(i+1)), 0.99*math.Sin(0.1*float64(i+1)))
		o.Add(i, [2]float32{float32(real(pole)), float32(imag(pole))}, [2]float32{0.1, 0.2})
		plain = append(plain, band{pole: pole, gain: 0.1 + 0.2i, side: 1})
	}
	for frame, x := range hiss(400) { // they swell to some 100
		down, up := o.Next(x, 0.1)
		var wantDown, wantUp float64
		for i := range plain {
			b := &plain[i]
			b.first = b.pole*b.first + b.gain*complex(float64(x), 0)
			b.second = b.pole*b.second + b.first
			level, phase := math.Hypot(real(b.second), imag(b.second)), math.Atan2(imag(b.second), real(b.second))
			b.slow = min(b.slow+0.1*(level-b.slow), level)
			// which side it is on is for the ear to judge
			b.side = float64(o[i/4].side[i%4])
			wantDown += b.slow * b.side * math.Abs(math.Cos(phase/2))
			wantUp += b.slow * math.Cos(2*phase)
		}
		if math.Abs(float64(down)-wantDown) > 0.1 || math.Abs(float64(up)-wantUp) > 0.1 {
			t.Fatalf("frame %d is %v and %v, not %v and %v", frame, down, up, wantDown, wantUp)
		}
	}
}
