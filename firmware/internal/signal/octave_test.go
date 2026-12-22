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
	var octaves Octaves
	var plain []band
	for i := range 11 {
		pole := complex(0.99*math.Cos(0.1*float64(i+1)), 0.99*math.Sin(0.1*float64(i+1)))
		octaves.Add(i, [2]float32{float32(real(pole)), float32(imag(pole))}, [2]float32{0.1, 0.2})
		plain = append(plain, band{pole: pole, gain: 0.1 + 0.2i, side: 1})
	}
	for frame, sample := range hiss(400) { // they swell to some 100
		down, up := octaves.Next(sample, 0.1)
		var wantDown, wantUp float64
		for i := range plain {
			band := &plain[i]
			band.first = band.pole*band.first + band.gain*complex(float64(sample), 0)
			band.second = band.pole*band.second + band.first
			level, phase := math.Hypot(real(band.second), imag(band.second)), math.Atan2(imag(band.second), real(band.second))
			band.slow = min(band.slow+0.1*(level-band.slow), level)
			// which side it is on is for the ear to judge
			band.side = float64(octaves[i/4].side[i%4])
			wantDown += band.slow * band.side * math.Abs(math.Cos(phase/2))
			wantUp += band.slow * math.Cos(2*phase)
		}
		if math.Abs(float64(down)-wantDown) > 0.1 || math.Abs(float64(up)-wantUp) > 0.1 {
			t.Fatalf("frame %d is %v and %v, not %v and %v", frame, down, up, wantDown, wantUp)
		}
	}
}
