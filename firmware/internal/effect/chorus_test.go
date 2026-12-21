package effect

import (
	"math"
	"testing"
)

// TestChorusBeats wants the voices of the chorus to move against each other,
// which makes a steady sine swell and fade, and to hold still at depth 0.
func TestChorusBeats(t *testing.T) {
	swing := func(depth float32) float64 {
		out := run(t, "chorus", sine(1000, 0.5, 3*Rate), 120, map[string]float32{"mix": 100, "depth": depth})[Rate:]
		lo, hi := 1.0, 0.0
		for n := 0; n+Rate/50 <= len(out); n += Rate / 50 {
			p := peak(out[n : n+Rate/50])
			lo, hi = min(lo, p), max(hi, p)
		}
		return 20 * math.Log10(hi/lo)
	}
	if db := swing(50); db < 3 {
		t.Errorf("at depth 50%% the voices swell by %.1f dB only", db)
	}
	if db := swing(0); db > 0.1 {
		t.Errorf("at depth 0 the voices swell by %.1f dB", db)
	}
}
