package signal

import (
	"math"
	"testing"
)

// A frequency shift with it must leave the mirror of a tone 40 dB down.
func TestHilbert(t *testing.T) {
	for _, hz := range []float64{40, 440, 10000} {
		var h Hilbert
		var o Spin
		var re, im [2]float64
		const shift, frames = 20, Rate
		for i := range 2 * frames {
			if i%64 == 0 {
				o.Tune(shift)
			}
			c, s := h.Process(float32(math.Sin(2 * math.Pi * hz * float64(i) / Rate)))
			o.Next()
			y := float64(c*o.Cos - s*o.Sin)
			if i < frames {
				continue
			}
			for j, f := range []float64{hz + shift, hz - shift} {
				w := 2 * math.Pi * f * float64(i) / Rate
				re[j] += y * math.Cos(w) * 2 / frames
				im[j] += y * math.Sin(w) * 2 / frames
			}
		}
		up, down := math.Hypot(re[0], im[0]), math.Hypot(re[1], im[1])
		if math.Abs(up-1) > 0.02 || down > 0.01 {
			t.Errorf("%v Hz: up %.4f, down %.4f", hz, up, down)
		}
	}
}
