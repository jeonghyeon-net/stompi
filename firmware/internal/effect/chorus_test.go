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
		low, high := 1.0, 0.0
		for n := 0; n+Rate/50 <= len(out); n += Rate / 50 {
			p := peak(out[n : n+Rate/50])
			low, high = min(low, p), max(high, p)
		}
		return 20 * math.Log10(high/low)
	}
	if decibels := swing(50); decibels < 3 {
		t.Errorf("at depth 50%% the voices swell by %.1f dB only", decibels)
	}
	if decibels := swing(0); decibels > 0.1 {
		t.Errorf("at depth 0 the voices swell by %.1f dB", decibels)
	}
}
