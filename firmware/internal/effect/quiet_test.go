package effect

import (
	"math"
	"math/rand/v2"
	"testing"
)

// Nothing in, nothing out: no block may hiss, hum or leave an offset of its
// own, whatever its knobs; and the hiss of a guitar at rest may grow only
// as much as the block's gain makes it.
func TestQuiet(t *testing.T) {
	for _, k := range Kinds() {
		if k.Files != "" {
			continue
		}
		t.Run(k.Name, func(t *testing.T) {
			r := rand.New(rand.NewPCG(5, 6))
			for range 20 {
				values := k.Defaults()
				for i, param := range k.Params {
					values[i] = param.Min + r.Float32()*(param.Max-param.Min)
				}
				out := play(k.New(), k, make([]float32, 2*Rate), func(_ int, p []float32) { copy(p, values) })
				if p := peak(out[Rate:]); p > 1e-6 {
					t.Fatalf("silence comes out at %.0f dB with %v", 20*math.Log10(p), values)
				}
			}
			hiss := make([]float32, 2*Rate)
			for i := range hiss {
				hiss[i] = 1e-4 * float32(r.NormFloat64())
			}
			out := play(k.New(), k, hiss, nil)
			if p := peak(out[Rate:]); p > 0.01 {
				t.Errorf("a guitar at rest comes out at %.0f dB", 20*math.Log10(p))
			} else {
				t.Logf("a guitar at rest comes out at %.0f dB", 20*math.Log10(p))
			}
		})
	}
}
