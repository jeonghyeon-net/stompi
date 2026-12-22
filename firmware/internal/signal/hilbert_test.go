package signal

import (
	"math"
	"testing"
)

// A frequency shift with it must leave the mirror of a tone 40 dB down.
func TestHilbert(t *testing.T) {
	for _, frequency := range []float64{40, 440, 10000} {
		var hilbert Hilbert
		var spin Spin
		var real, imaginary [2]float64
		const shift, frames = 20, Rate
		for i := range 2 * frames {
			if i%64 == 0 {
				spin.Tune(shift)
			}
			c, s := hilbert.Process(float32(math.Sin(2 * math.Pi * frequency * float64(i) / Rate)))
			spin.Next()
			turned := float64(c*spin.Cosine - s*spin.Sine)
			if i < frames {
				continue
			}
			for j, f := range []float64{frequency + shift, frequency - shift} {
				w := 2 * math.Pi * f * float64(i) / Rate
				real[j] += turned * math.Cos(w) * 2 / frames
				imaginary[j] += turned * math.Sin(w) * 2 / frames
			}
		}
		up, down := math.Hypot(real[0], imaginary[0]), math.Hypot(real[1], imaginary[1])
		if math.Abs(up-1) > 0.02 || down > 0.01 {
			t.Errorf("%v Hz: up %.4f, down %.4f", frequency, up, down)
		}
	}
}
