package effect

import (
	"math"
	"testing"
)

// TestWahPedal finds the peak of the filter with the pedal down and up.
func TestWahPedal(t *testing.T) {
	hz := spread(600)
	for _, c := range []struct{ pedal, want float32 }{{0, 350}, {50, 877}, {100, 2200}} {
		db := response(t, "wah", map[string]float32{"mode": 2, "pedal": c.pedal}, hz)
		best := 0
		for i := range db {
			if db[i] > db[best] {
				best = i
			}
		}
		if r := hz[best] / float64(c.want); r < 0.95 || r > 1.05 {
			t.Errorf("pedal %v%%: the peak is at %.0f Hz, want %v", c.pedal, hz[best], c.want)
		}
		if db[best] < 3 {
			t.Errorf("pedal %v%%: the peak is only %.1f dB", c.pedal, db[best])
		}
	}
}

// TestWahEnvelope plays a loud note that fades: the filter opens with it and
// closes as it fades.
func TestWahEnvelope(t *testing.T) {
	k := Find("wah")
	w := k.New().(*wah)
	p := k.Defaults()
	ctx := Context{Tempo: 120}
	x := make([]float32, Frames)
	var at []float32
	for n := 0; n < 2*Rate; n += Frames {
		level := 0.5 * math.Exp(-float64(n)/Rate*4)
		for i := range x {
			x[i] = float32(level * math.Sin(2*math.Pi*440*float64(n+i)/Rate))
		}
		w.Process(x, p, &ctx)
		at = append(at, w.hz)
	}
	if hz := at[Rate/10/Frames]; hz < 1200 {
		t.Errorf("a loud note opens the filter to %.0f Hz only", hz)
	}
	for i := Rate / 10 / Frames; i+1 < len(at); i++ {
		if at[i+1] > at[i]*1.001 {
			t.Fatalf("the filter opens as the note fades, at %.0f Hz", at[i])
		}
	}
	if hz := at[len(at)-1]; hz > 400 {
		t.Errorf("a faded note leaves the filter at %.0f Hz", hz)
	}
}

func TestWahModes(t *testing.T) {
	switchClicks(t, "wah", "mode", map[string]float32{"rate": 3})
}
