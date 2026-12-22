package effect

import (
	"math"
	"testing"
)

// TestWahPedal finds the peak of the filter with the pedal down and up.
func TestWahPedal(t *testing.T) {
	frequency := spread(600)
	for _, test := range []struct{ pedal, want float32 }{{0, 350}, {50, 877}, {100, 2200}} {
		decibels := response(t, "wah", map[string]float32{"mode": 2, "pedal": test.pedal}, frequency)
		best := 0
		for i := range decibels {
			if decibels[i] > decibels[best] {
				best = i
			}
		}
		if r := frequency[best] / float64(test.want); r < 0.95 || r > 1.05 {
			t.Errorf("pedal %v%%: the peak is at %.0f Hz, want %v", test.pedal, frequency[best], test.want)
		}
		if decibels[best] < 3 {
			t.Errorf("pedal %v%%: the peak is only %.1f dB", test.pedal, decibels[best])
		}
	}
}

// TestWahEnvelope plays a loud note that fades: the filter opens with it and
// closes as it fades.
func TestWahEnvelope(t *testing.T) {
	kind := Find("wah")
	wah := kind.New().(*wah)
	knobs := kind.Defaults()
	context := Context{Tempo: 120}
	samples := make([]float32, Frames)
	var at []float32
	for n := 0; n < 2*Rate; n += Frames {
		level := 0.5 * math.Exp(-float64(n)/Rate*4)
		for i := range samples {
			samples[i] = float32(level * math.Sin(2*math.Pi*440*float64(n+i)/Rate))
		}
		wah.Process(samples, knobs, &context)
		at = append(at, wah.frequency)
	}
	if frequency := at[Rate/10/Frames]; frequency < 1200 {
		t.Errorf("a loud note opens the filter to %.0f Hz only", frequency)
	}
	for i := Rate / 10 / Frames; i+1 < len(at); i++ {
		if at[i+1] > at[i]*1.001 {
			t.Fatalf("the filter opens as the note fades, at %.0f Hz", at[i])
		}
	}
	if frequency := at[len(at)-1]; frequency > 400 {
		t.Errorf("a faded note leaves the filter at %.0f Hz", frequency)
	}
}

func TestWahModes(t *testing.T) {
	switchClicks(t, "wah", "mode", map[string]float32{"rate": 3})
}
