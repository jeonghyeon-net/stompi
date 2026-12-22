package signal

import (
	"math"
	"testing"
)

// There and back again: as loud, no noise, and a delay of a few frames.
func TestConverter(t *testing.T) {
	for _, rate := range []int{22050, 32000, 44100, 88200, 96000, 192000} {
		there, err := NewConverter(Rate, rate)
		if err != nil {
			t.Fatal(err)
		}
		back, err := NewConverter(rate, Rate)
		if err != nil {
			t.Fatal(err)
		}
		for _, frequency := range []float64{100, 1000, 8000} {
			there.Settle(0)
			back.Settle(0)
			var sine, cosine, power float64
			other := make([]float32, 1024)
			const settled, frames = 4800, 48000
			var out []float32
			for at := 0; at < settled+frames; at += 32 {
				samples := make([]float32, 32)
				for i := range samples {
					samples[i] = float32(math.Sin(2 * math.Pi * frequency * float64(at+i) / Rate))
				}
				if n := back.Process(samples, other[:there.Process(other, samples)]); n != len(samples) {
					t.Fatalf("%d Hz: %d frames of %d", rate, n, len(samples))
				}
				out = append(out, samples...)
			}
			for i, v := range out[settled:] {
				s, c := math.Sincos(2 * math.Pi * frequency * float64(settled+i) / Rate)
				sine += float64(v) * s / frames * 2
				cosine += float64(v) * c / frames * 2
				power += float64(v) * float64(v) / frames * 2
			}
			gain := math.Hypot(sine, cosine)
			rest := math.Sqrt(math.Abs(power-gain*gain)) / gain
			delay := -math.Atan2(cosine, sine) / (2 * math.Pi * frequency) * Rate
			t.Logf("%6d Hz, %4.0f Hz: %+.3f dB, the rest %.0f dB, %.1f frames late", rate, frequency, 20*math.Log10(gain), 20*math.Log10(rest+1e-9), delay)
			if math.Abs(20*math.Log10(gain)) > 0.05 || rest > 3e-4 || frequency < 200 && delay > 20 {
				t.Errorf("%d Hz, %g Hz: gain %g, the rest %g, %g frames late", rate, frequency, gain, rest, delay)
			}
		}
	}
}
