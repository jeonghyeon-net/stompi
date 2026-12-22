package signal

import (
	"math"
	"testing"
)

func TestExp2(t *testing.T) {
	for x := float32(-20); x <= 20; x += 0.001 {
		want := math.Exp2(float64(x))
		if d := math.Abs(float64(Exp2(x))/want - 1); d > 5e-6 {
			t.Fatalf("Exp2(%v) is off by %v", x, d)
		}
	}
}

func TestLog2(t *testing.T) {
	for x := float32(1e-6); x <= 1e6; x *= 1.001 {
		if d := math.Abs(float64(Log2(x)) - math.Log2(float64(x))); d > 1e-5 {
			t.Fatalf("Log2(%v) is off by %v", x, d)
		}
	}
	if v := Log2(0); v > -125 {
		t.Errorf("Log2(0) is %v", v)
	}
}

func TestAllpass(t *testing.T) {
	coefficient := AllpassGain(1000)
	for _, frequency := range []float64{50, 1000, 15000} {
		var allpass Allpass
		near(t, "allpass at some Hz", gain(frequency, func(sample float32) float32 { return allpass.Process(sample, coefficient) }), 0, 0.01)
	}
	// at its frequency the phase is -90°: a sine comes out as minus a cosine
	var allpass Allpass
	var dot float64
	for i := range Rate {
		w := 2 * math.Pi * 1000 * float64(i) / Rate
		y := allpass.Process(float32(math.Sin(w)), coefficient)
		if i >= Rate/2 {
			dot += float64(y) * math.Cos(w)
		}
	}
	near(t, "minus the cosine", dot/(Rate/4), -1, 0.01)
}
