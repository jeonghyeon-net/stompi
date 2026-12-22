package effect

import "testing"

// TestFlangerComb holds the delay at 1 ms: the copy cancels the sound at
// 500 Hz, 1.5 kHz and so on, and doubles it at 1 kHz, 2 kHz.
func TestFlangerComb(t *testing.T) {
	decibels := response(t, "flanger", map[string]float32{"depth": 0, "spread": 0, "cut": 20, "delay": 1, "feedback": 0},
		[]float64{500, 1000, 1500, 2000, 2500})
	for i, want := range []bool{true, false, true, false, true} {
		if notch := decibels[i] < -22; notch != want {
			t.Errorf("at %d Hz: %.1f dB", 500*(i+1), decibels[i])
		}
	}
	// feedback deepens the peaks; much of it stays bounded
	decibels = response(t, "flanger", map[string]float32{"depth": 0, "spread": 0, "cut": 20, "delay": 1, "feedback": 95}, []float64{1000})
	if decibels[0] < 10 || decibels[0] > 24 {
		t.Errorf("at the most feedback the peak is %.1f dB", decibels[0])
	}
}

// TestFlangerSweep wants the first notch to sweep over octaves.
func TestFlangerSweep(t *testing.T) {
	kind := Find("flanger")
	flanger := newFlanger()
	in := guitar(2, 110)
	runBlock(t, kind, wide(flanger), in, 120, map[string]float32{"rate": 1})
	if flanger.octave[1] < 5 || flanger.octave[1] > 7 {
		t.Errorf("the delay rests at 2^%.2f frames, want 1 ms", flanger.octave[1])
	}
}
