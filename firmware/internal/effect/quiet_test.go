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
	for _, kind := range Kinds() {
		if kind.Files != "" {
			continue
		}
		t.Run(kind.Name, func(t *testing.T) {
			random := rand.New(rand.NewPCG(5, 6))
			for range 20 {
				values := kind.Defaults()
				for i, parameter := range kind.Parameters {
					values[i] = parameter.Min + random.Float32()*(parameter.Max-parameter.Min)
				}
				out := play(kind.New(), kind, make([]float32, 2*Rate), func(_ int, knobs []float32) { copy(knobs, values) })
				if p := peak(out[Rate:]); p > 1e-6 {
					t.Fatalf("silence comes out at %.0f dB with %v", 20*math.Log10(p), values)
				}
			}
			hiss := make([]float32, 2*Rate)
			for i := range hiss {
				hiss[i] = 1e-4 * float32(random.NormFloat64())
			}
			out := play(kind.New(), kind, hiss, nil)
			if p := peak(out[Rate:]); p > 0.01 {
				t.Errorf("a guitar at rest comes out at %.0f dB", 20*math.Log10(p))
			} else {
				t.Logf("a guitar at rest comes out at %.0f dB", 20*math.Log10(p))
			}
		})
	}
}
