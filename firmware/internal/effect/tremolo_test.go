package effect

import (
	"math"
	"testing"
)

// steady is a sound that does not change, through which a tremolo shows its
// level as it is.
func steady(seconds float64) []float32 {
	samples := make([]float32, int(seconds*Rate))
	for i := range samples {
		samples[i] = 0.5
	}
	return samples
}

func TestTremoloPeriod(t *testing.T) {
	for choice := range Find("tremolo").Parameters[3].Choices {
		mode := float32(choice)
		if choice == 1 {
			continue // its lows and highs swap: steady sound has no highs to show it
		}
		got := period(run(t, "tremolo", steady(3), 120, map[string]float32{"sync": note("1/8"), "mode": mode})[Rate/2:])
		if math.Abs(got-0.25) > 0.001 {
			t.Errorf("mode %d at 1/8 and 120 BPM: a period of %.4f s, want 0.25", choice, got)
		}
		got = period(run(t, "tremolo", steady(3), 120, map[string]float32{"rate": 7, "mode": mode})[Rate/2:])
		if math.Abs(got-1.0/7) > 0.001 {
			t.Errorf("mode %d at 7 Hz: a period of %.4f s", choice, got)
		}
	}
}

// TestTremoloTempo changes the tempo while it plays: the level must follow
// without a jump.
func TestTremoloTempo(t *testing.T) {
	kind := Find("tremolo")
	block := kind.New()
	knobs := kind.Defaults()
	knobs[knob(t, kind, "sync")] = note("1/16")
	knobs[knob(t, kind, "depth")] = 100
	samples := steady(2)
	context := Context{Tempo: 120}
	for n := 0; n+Frames <= len(samples); n += Frames {
		if n == Rate {
			context.Tempo = 97
		}
		block.Process(samples[n:n+Frames], knobs, &context)
	}
	if got := period(samples[Rate*3/2:]); math.Abs(got-0.25*60/97) > 0.001 {
		t.Errorf("at 97 BPM a period of %.4f s", got)
	}
	for i := Rate / 100; i < len(samples); i++ {
		if d := math.Abs(float64(samples[i] - samples[i-1])); d > 0.005 {
			t.Fatalf("the level jumps by %.3f at %d", d, i)
		}
	}
}

// TestTremoloChop wants depth 100% to silence the sound in each period, with
// no edge sharp enough to click.
func TestTremoloChop(t *testing.T) {
	for mode, most := range []float32{0.005, 0.005, 0.005, 0.02, 0.02, 0.02} {
		samples := run(t, "tremolo", steady(2), 120, map[string]float32{"rate": 10, "depth": 100, "mode": float32(mode)})[Rate/2:]
		low, high := samples[0], samples[0]
		for i, v := range samples {
			low, high = min(low, v), max(high, v)
			if i > 0 && math.Abs(float64(v-samples[i-1])) > float64(most) {
				t.Fatalf("mode %d jumps by %.3f", mode, v-samples[i-1])
			}
		}
		if mode != 2 && (low > 0.06 || high < 0.49) {
			t.Errorf("mode %d goes from %.3f to %.3f, want 0 to 0.5", mode, low, high)
		}
		if mode == 2 && low > 0.04 {
			t.Errorf("optical goes down to %.3f only", low)
		}
	}
}

func TestTremoloModes(t *testing.T) {
	switchClicks(t, "tremolo", "mode", map[string]float32{"depth": 100})
}
