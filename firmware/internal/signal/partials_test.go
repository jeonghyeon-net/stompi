package signal

import (
	"math"
	"testing"
)

// A shifted wave is as loud as it was and goes on where it is told to.
func TestShifted(t *testing.T) {
	for _, ratio := range []float64{0.25, 0.5, 0.9, 1, 1.5, 2, 4} {
		for _, frequency := range []float64{41.2, 82.4, 110, 333, 1000, 2222, 4000} {
			if frequency*ratio > 9000 {
				continue
			}
			partials := NewPartials()
			shifted := NewShifted(partials)
			var in, out [Stretch]float32
			const begin, end, ago = 400, 700, 700.25
			step := 2 * math.Pi * frequency / Rate
			var cosines, sines float64
			for i := range end {
				for j := range in {
					in[j] = float32(math.Sin(step * float64(i*Stretch+j)))
				}
				partials.Listen(&in)
				if i == begin {
					shifted.Align(partials, ago, float32(ratio))
				}
				if i < begin {
					continue
				}
				shifted.Play(&out, partials, float32(ratio))
				for j, v := range out {
					at := float64((begin+1)*Stretch-1) - ago + float64((i-begin)*Stretch+j)*ratio
					sine, cosine := math.Sincos(step * at)
					sines += float64(v) * sine
					cosines += float64(v) * cosine
				}
			}
			level, phase := 2*math.Hypot(sines, cosines)/((end-begin)*Stretch), math.Atan2(cosines, sines)
			if math.Abs(level-1) > 0.06 || math.Abs(phase) > 0.2 {
				t.Errorf("%.0f Hz times %.2f is at %.3f of its level and %.2f radians off", frequency, ratio, level, phase)
			}
		}
	}
}
