package effect

import (
	"math"
	"testing"
)

// TestVibratoDepth wants depth 100% to bend a semitone each way at any rate.
func TestVibratoDepth(t *testing.T) {
	for _, rate := range []float32{1, 5, 10} {
		out := run(t, "vibrato", sine(1000, 0.5, 3*Rate), 120, map[string]float32{"rate": rate, "depth": 100})[Rate:]
		down, up := bend(out, 1000)
		if math.Abs(down+100) > 8 || math.Abs(up-100) > 8 {
			t.Errorf("at %v Hz it bends from %.0f to %.0f cents", rate, down, up)
		}
	}
	out := run(t, "vibrato", sine(1000, 0.5, 2*Rate), 120, map[string]float32{"rate": 5, "voicing": 1, "depth": 100})[Rate:]
	if down, up := bend(out, 1000); up-down < 20 {
		t.Errorf("the vibe bends from %.0f to %.0f cents only", down, up)
	}
}

// TestVibratoRate finds the period of the bend.
func TestVibratoRate(t *testing.T) {
	out := run(t, "vibrato", sine(1000, 0.5, 3*Rate), 120, map[string]float32{"sync": note("1/8"), "depth": 100})[Rate:]
	p := pitches(out)
	bent := make([]float32, len(p))
	for i, f := range p {
		bent[i] = float32(f)
	}
	// a half cycle of 1 kHz is 0.5 ms
	if got := period(bent) * Rate * 0.0005; math.Abs(got-0.25) > 0.005 {
		t.Errorf("at 1/8 and 120 BPM the pitch bends every %.3f s", got)
	}
}

func TestVibratoVoicing(t *testing.T) {
	switchClicks(t, "vibrato", "voicing", map[string]float32{})
}
