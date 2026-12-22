package effect

import (
	"math"
	"testing"
)

// equalizerGain returns the gain in dB of a kind at a frequency with some knobs
// turned.
func equalizerGain(kind *Kind, frequency float64, values map[string]float32) float64 {
	return at(settled(kind, frequency, 0.1, values), frequency) - 20*math.Log10(0.1)
}

func TestGraphicEqualizer(t *testing.T) {
	kind := Find("graphic-equalizer")
	for band, frequency := range centres {
		if band == 0 {
			frequency = 15 // well into the shelf
		}
		for _, decibels := range []float32{12, -12, 5} {
			got := equalizerGain(kind, float64(frequency), map[string]float32{kind.Parameters[band].Name: decibels})
			if math.Abs(got-float64(decibels)) > 0.1 {
				t.Errorf("band at %v Hz set to %v dB: %.2f dB", frequency, decibels, got)
			}
		}
	}
	if got := equalizerGain(kind, 1000, map[string]float32{"level": -6}); math.Abs(got+6) > 0.05 {
		t.Errorf("level -6 dB: %.2f dB", got)
	}
}

func TestParametricEqualizer(t *testing.T) {
	kind := Find("parametric-equalizer")
	for _, test := range []struct {
		frequency float64
		values    map[string]float32
		want      float64
	}{
		{1000, nil, 0},
		{200, map[string]float32{"cut1": 200}, -3},
		{5000, map[string]float32{"cut2": 5000}, -3},
		{60, map[string]float32{"frequency1": 600, "gain1": 12}, 12},
		{200, map[string]float32{"frequency1": 200, "gain1": 12}, 6},
		{1000, map[string]float32{"frequency2": 1000, "gain2": 9, "quality2": 2}, 9},
		{3000, map[string]float32{"frequency3": 3000, "gain3": -15, "quality3": 4}, -15},
		{16000, map[string]float32{"frequency4": 2000, "gain4": -9}, -9},
		{2000, map[string]float32{"frequency4": 2000, "gain4": -9}, -4.5},
	} {
		if got := equalizerGain(kind, test.frequency, test.values); math.Abs(got-test.want) > 0.3 {
			t.Errorf("%v at %v Hz: %.2f dB, not %v", test.values, test.frequency, got, test.want)
		}
	}
}
