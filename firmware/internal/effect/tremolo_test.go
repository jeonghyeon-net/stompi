package effect

import (
	"math"
	"testing"
)

// steady is a sound that does not change, through which a tremolo shows its
// level as it is.
func steady(seconds float64) []float32 {
	x := make([]float32, int(seconds*Rate))
	for i := range x {
		x[i] = 0.5
	}
	return x
}

func TestTremoloPeriod(t *testing.T) {
	for mode := range Find("tremolo").Params[3].Choices {
		m := float32(mode)
		if mode == 1 {
			continue // its lows and highs swap: steady sound has no highs to show it
		}
		got := period(run(t, "tremolo", steady(3), 120, map[string]float32{"sync": note("1/8"), "mode": m})[Rate/2:])
		if math.Abs(got-0.25) > 0.001 {
			t.Errorf("mode %d at 1/8 and 120 BPM: a period of %.4f s, want 0.25", mode, got)
		}
		got = period(run(t, "tremolo", steady(3), 120, map[string]float32{"rate": 7, "mode": m})[Rate/2:])
		if math.Abs(got-1.0/7) > 0.001 {
			t.Errorf("mode %d at 7 Hz: a period of %.4f s", mode, got)
		}
	}
}

// TestTremoloTempo changes the tempo while it plays: the level must follow
// without a jump.
func TestTremoloTempo(t *testing.T) {
	k := Find("tremolo")
	b := k.New()
	p := k.Defaults()
	p[knob(t, k, "sync")] = note("1/16")
	p[knob(t, k, "depth")] = 100
	x := steady(2)
	ctx := Context{Tempo: 120}
	for n := 0; n+Frames <= len(x); n += Frames {
		if n == Rate {
			ctx.Tempo = 97
		}
		b.Process(x[n:n+Frames], p, &ctx)
	}
	if got := period(x[Rate*3/2:]); math.Abs(got-0.25*60/97) > 0.001 {
		t.Errorf("at 97 BPM a period of %.4f s", got)
	}
	for i := Rate / 100; i < len(x); i++ {
		if d := math.Abs(float64(x[i] - x[i-1])); d > 0.005 {
			t.Fatalf("the level jumps by %.3f at %d", d, i)
		}
	}
}

// TestTremoloChop wants depth 100% to silence the sound in each period, with
// no edge sharp enough to click.
func TestTremoloChop(t *testing.T) {
	for mode, most := range []float32{0.005, 0.005, 0.005, 0.02, 0.02, 0.02} {
		x := run(t, "tremolo", steady(2), 120, map[string]float32{"rate": 10, "depth": 100, "mode": float32(mode)})[Rate/2:]
		lo, hi := x[0], x[0]
		for i, v := range x {
			lo, hi = min(lo, v), max(hi, v)
			if i > 0 && math.Abs(float64(v-x[i-1])) > float64(most) {
				t.Fatalf("mode %d jumps by %.3f", mode, v-x[i-1])
			}
		}
		if mode != 2 && (lo > 0.06 || hi < 0.49) {
			t.Errorf("mode %d goes from %.3f to %.3f, want 0 to 0.5", mode, lo, hi)
		}
		if mode == 2 && lo > 0.04 {
			t.Errorf("opto goes down to %.3f only", lo)
		}
	}
}

func TestTremoloModes(t *testing.T) {
	switchClicks(t, "tremolo", "mode", map[string]float32{"depth": 100})
}
