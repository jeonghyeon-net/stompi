package effect

import (
	"math"
	"testing"
)

// flat opens the cuts of an equalizer and turns every gain to nothing, and then some knobs.
func flat(kind *Kind, values map[string]float32) map[string]float32 {
	all := map[string]float32{}
	for _, parameter := range kind.Parameters {
		if parameter.Unit == "dB" {
			all[parameter.Name] = 0
		}
		switch parameter.Name {
		case "cut1":
			all["cut1"] = parameter.Min
		case "cut2":
			all["cut2"] = parameter.Max
		}
	}
	for name, value := range values {
		all[name] = value
	}
	return all
}

// equalizerGain returns the gain in dB of a kind at a frequency with some knobs
// turned, for a wave that is not bent.
func equalizerGain(kind *Kind, frequency float64, values map[string]float32) float64 {
	return at(settled(kind, frequency, 0.02, values), frequency) - 20*math.Log10(0.02)
}

func TestGraphicEqualizer(t *testing.T) {
	kind := Find("graphic-equalizer")
	for band, frequency := range centres {
		switch band { // well into the shelves
		case 0:
			frequency = 15
		case len(centres) - 1:
			frequency = 20000
		}
		for _, decibels := range []float32{12, -12, 5} {
			got := equalizerGain(kind, float64(frequency), flat(kind, map[string]float32{kind.Parameters[band].Name: decibels}))
			if math.Abs(got-float64(decibels)) > 0.1 {
				t.Errorf("band at %v Hz set to %v dB: %.2f dB", frequency, decibels, got)
			}
		}
	}
	if got := equalizerGain(kind, 1000, flat(kind, map[string]float32{"level": -6})); math.Abs(got+6) > 0.05 {
		t.Errorf("level -6 dB: %.2f dB", got)
	}
}

// The exciter makes nothing of two strings that neither of them has below its highs.
func TestExciterDoesNotCrackle(t *testing.T) {
	in := sine(3000, 0.05, Rate)
	for i, v := range sine(3400, 0.05, Rate) {
		in[i] += v
	}
	out := run(t, "exciter", in, 120, map[string]float32{"highs": 100, "lows": 0, "frequency": 1000})[Rate/2:]
	if under := at(out, 6000) - max(at(out, 400), at(out, 800), at(out, 2600)); under < 35 {
		t.Errorf("what lies between two strings is only %.1f dB under the sparkle", under)
	}
}

// Three equalizers in a row, as they come, leave room above the picks.
func TestEqualizersInARow(t *testing.T) {
	names := []string{"graphic-equalizer", "parametric-equalizer", "tilt", "exciter", "pickup"}
	dull := pole(1500, 1) // as pickups and strings are
	in := guitar(2, 82.4, 110, 146.8, 196, 246.9, 329.6)
	for i := range in {
		in[i], _ = dull.Process(in[i])
	}
	for i, scale := 0, float32(0.4/peak(in)); i < len(in); i++ {
		in[i] *= scale
	}
	for _, first := range names {
		for _, second := range names {
			for _, third := range names {
				if first == second || second == third || first == third {
					continue
				}
				if p := 20 * math.Log10(peak(run(t, third, run(t, second, run(t, first, in, 120, nil), 120, nil), 120, nil))); p > -1 {
					t.Errorf("%s, %s and %s: a peak of %.1f dB", first, second, third, p)
				}
			}
		}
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
		{90, map[string]float32{"frequency1": 900, "gain1": 12}, 12},
		{200, map[string]float32{"frequency1": 200, "gain1": 12}, 6},
		{1000, map[string]float32{"frequency2": 1000, "gain2": 9, "quality2": 2}, 9},
		{3000, map[string]float32{"frequency3": 3000, "gain3": -15, "quality3": 4}, -15},
		{7000, map[string]float32{"frequency4": 1000, "gain4": -9}, -9},
		{2000, map[string]float32{"frequency4": 2000, "gain4": -9}, -4.5},
	} {
		if got := equalizerGain(kind, test.frequency, flat(kind, test.values)); math.Abs(got-test.want) > 0.3 {
			t.Errorf("%v at %v Hz: %.2f dB, not %v", test.values, test.frequency, got, test.want)
		}
	}
}
