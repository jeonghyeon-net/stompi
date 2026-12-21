package effect

import (
	"math"
	"testing"
)

// selfSimilarity returns how much a sound is like itself a lag later, from -1 to 1.
func selfSimilarity(x []float32, lag int) float64 {
	var c, a, b float64
	for i := 0; i+lag < len(x); i++ {
		c += float64(x[i]) * float64(x[i+lag])
		a += float64(x[i]) * float64(x[i])
		b += float64(x[i+lag]) * float64(x[i+lag])
	}
	return c / math.Sqrt(a*b)
}

func TestOctaverHalves(t *testing.T) {
	k := Find("octaver")
	notes := []float64{41.2, 55, 73.4, 82.4, 110, 146.8, 196, 246.9, 329.6}
	check := func(what string, x []float32, hz float64) {
		period := Rate / hz
		at := func(lag float64) float64 { return selfSimilarity(x, int(math.Round(lag))) }
		if one, two := at(period), at(2*period); one > -0.5 || two < 0.8 {
			t.Errorf("%s at %.1f Hz: like itself %.2f a period later and %.2f two later", what, hz, one, two)
		}
	}
	for _, hz := range notes {
		out := playWith(k, k.New(), guitar(1, hz), 120, map[string]float32{"dry": -60, "tone": 4000})
		check("alone", out[Rate/5:Rate*4/5], hz)
	}
	// one note after another: each must lock again soon after it starts
	for _, order := range [][]float64{notes, {329.6, 41.2, 246.9, 55, 196, 73.4, 146.8, 82.4, 110}} {
		in := guitar(float64(len(order)), order...)
		out := playWith(k, k.New(), in, 120, map[string]float32{"dry": -60, "tone": 4000})
		for n, hz := range order {
			check("after another", out[n*Rate+Rate/5:n*Rate+Rate*4/5], hz)
		}
	}
}

func TestOctaverTwoDown(t *testing.T) {
	k := Find("octaver")
	for _, hz := range []float64{55, 110, 196} {
		out := playWith(k, k.New(), guitar(1, hz), 120, map[string]float32{"dry": -60, "down": -60, "down2": 0, "tone": 4000})
		x := out[Rate/5 : Rate*4/5]
		if c := selfSimilarity(x, int(math.Round(4*Rate/hz))); c < 0.8 {
			t.Errorf("at %.0f Hz two octaves down is like itself %.2f four periods later", hz, c)
		}
	}
}
