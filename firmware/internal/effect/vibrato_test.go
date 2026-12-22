package effect

import (
	"math"
	"testing"
)

// TestVibratoDepth wants depth 100% to bend two semitones each way at any rate.
func TestVibratoDepth(t *testing.T) {
	for _, rate := range []float32{1, 5, 10} {
		out := run(t, "vibrato", sine(1000, 0.5, 3*Rate), 120, map[string]float32{"rate": rate, "depth": 100, "throb": 0, "spread": 0})[Rate:]
		down, up := bend(out, 1000)
		if math.Abs(down+215) > 20 || math.Abs(up-195) > 20 {
			t.Errorf("at %v Hz it bends from %.0f to %.0f cents", rate, down, up)
		}
	}
}

// TestVibratoRate finds the period of the bend.
func TestVibratoRate(t *testing.T) {
	out := run(t, "vibrato", sine(1000, 0.5, 3*Rate), 120, map[string]float32{"sync": note("1/8"), "depth": 100, "spread": 0})[Rate:]
	pitches := pitches(out)
	bent := make([]float32, len(pitches))
	for i, f := range pitches {
		bent[i] = float32(f)
	}
	// a half cycle of 1 kHz is 0.5 ms
	if got := period(bent) * Rate * 0.0005; math.Abs(got-0.25) > 0.005 {
		t.Errorf("at 1/8 and 120 BPM the pitch bends every %.3f s", got)
	}
}
