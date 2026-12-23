package effect

import (
	"math"
	"testing"
)

// selfSimilarity returns how much a sound is like itself a lag later, from -1 to 1.
func selfSimilarity(samples []float32, lag int) float64 {
	var product, first, second float64
	for i := 0; i+lag < len(samples); i++ {
		product += float64(samples[i]) * float64(samples[i+lag])
		first += float64(samples[i]) * float64(samples[i])
		second += float64(samples[i+lag]) * float64(samples[i+lag])
	}
	return product / math.Sqrt(first*second)
}

func TestOctaverHalves(t *testing.T) {
	kind := Find("octaver")
	notes := []float64{41.2, 55, 73.4, 82.4, 110, 146.8, 196, 246.9, 329.6}
	check := func(what string, samples []float32, frequency float64) {
		period := Rate / frequency
		at := func(lag float64) float64 { return selfSimilarity(samples, int(math.Round(lag))) }
		if one, two := at(period), at(2*period); one > -0.5 || two < 0.8 {
			t.Errorf("%s at %.1f Hz: like itself %.2f a period later and %.2f two later", what, frequency, one, two)
		}
	}
	for _, frequency := range notes {
		out := playWith(kind, kind.New(), guitar(1, frequency), 120, map[string]float32{"dry": -60, "down2": -60, "tone": 4000})
		check("alone", out[Rate/5:Rate*4/5], frequency)
	}
	// one note after another: each must lock again soon after it starts
	for _, order := range [][]float64{notes, {329.6, 41.2, 246.9, 55, 196, 73.4, 146.8, 82.4, 110}} {
		in := guitar(float64(len(order)), order...)
		out := playWith(kind, kind.New(), in, 120, map[string]float32{"dry": -60, "down2": -60, "tone": 4000})
		for n, frequency := range order {
			check("after another", out[n*Rate+Rate/5:n*Rate+Rate*4/5], frequency)
		}
	}
}

func TestOctaverTwoDown(t *testing.T) {
	kind := Find("octaver")
	for _, frequency := range []float64{55, 110, 196} {
		out := playWith(kind, kind.New(), guitar(1, frequency), 120, map[string]float32{"dry": -60, "down": -60, "down2": 0, "tone": 4000})
		samples := out[Rate/5 : Rate*4/5]
		if c := selfSimilarity(samples, int(math.Round(4*Rate/frequency))); c < 0.8 {
			t.Errorf("at %.0f Hz two octaves down is like itself %.2f four periods later", frequency, c)
		}
	}
}
