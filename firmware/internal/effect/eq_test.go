package effect

import (
	"math"
	"testing"
)

// response returns the gain in dB of a kind at hz with some knobs turned.
func response(k *Kind, hz float64, values map[string]float32) float64 {
	return at(settled(k, hz, 0.1, values), hz) - 20*math.Log10(0.1)
}

func TestGraphicEQ(t *testing.T) {
	k := Find("eq")
	for v, centres := range centres {
		for band, hz := range centres {
			for _, db := range []float32{12, -12, 5} {
				name := k.Params[band].Name
				got := response(k, float64(hz), map[string]float32{name: db, "voicing": float32(v)})
				if math.Abs(got-float64(db)) > 0.1 {
					t.Errorf("voicing %d, band at %v Hz set to %v dB: %.2f dB", v, hz, db, got)
				}
			}
		}
	}
	if got := response(k, 1000, map[string]float32{"level": -6}); math.Abs(got+6) > 0.05 {
		t.Errorf("level -6 dB: %.2f dB", got)
	}
}

func TestParametricEQ(t *testing.T) {
	k := Find("parametric")
	for _, c := range []struct {
		hz     float64
		values map[string]float32
		want   float64
	}{
		{1000, nil, 0},
		{200, map[string]float32{"cut1": 200}, -3},
		{5000, map[string]float32{"cut2": 5000}, -3},
		{60, map[string]float32{"frequency1": 600, "gain1": 12}, 12},
		{200, map[string]float32{"frequency1": 200, "gain1": 12}, 6},
		{1000, map[string]float32{"frequency2": 1000, "gain2": 9, "q2": 2}, 9},
		{3000, map[string]float32{"frequency3": 3000, "gain3": -15, "q3": 4}, -15},
		{16000, map[string]float32{"frequency4": 2000, "gain4": -9}, -9},
		{2000, map[string]float32{"frequency4": 2000, "gain4": -9}, -4.5},
	} {
		if got := response(k, c.hz, c.values); math.Abs(got-c.want) > 0.3 {
			t.Errorf("%v at %v Hz: %.2f dB, not %v", c.values, c.hz, got, c.want)
		}
	}
}
