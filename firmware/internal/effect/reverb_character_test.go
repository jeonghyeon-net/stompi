package effect

import (
	"math"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/dsp"
)

// The three modes must sound unlike each other at the same knobs: a room
// has its walls heard first, a hall builds up slowly and keeps its lows
// longest, and a plate is dense at once and brightest.
func TestReverbCharacter(t *testing.T) {
	const room, hall, plate = 0, 1, 2
	k := Find("reverb")
	response := func(mode int) []float32 {
		in := make([]float32, 3*Rate)
		in[0] = 1
		return playWith(k, k.New(), in, 120, map[string]float32{"mode": float32(mode), "mix": 100, "pre": 0})
	}
	energy := func(x []float32, from, to float64) (e float64) {
		for _, v := range x[int(from*Rate):int(to*Rate)] {
			e += float64(v) * float64(v)
		}
		return e
	}
	band := func(x []float32, low bool, hz float64) []float32 {
		var f dsp.Biquad
		if low {
			f.LowPass(hz, 0.707)
		} else {
			f.HighPass(hz, 0.707)
		}
		y := make([]float32, len(x))
		for i, v := range x {
			y[i] = f.Process(v)
		}
		return y
	}
	var early, bright, bass [3]float64
	var peak [3]int
	for m := range 3 {
		x := response(m)
		early[m] = energy(x, 0, 0.06) / energy(x, 0.06, 0.5)
		bright[m] = energy(band(x, false, 3000), 0.1, 0.6) / energy(x, 0.1, 0.6)
		bass[m] = rt60(band(x, true, 250)) / rt60(band(x, false, 2000))
		envelope := 0.0
		for i, v := range x[:Rate/2] {
			envelope += 0.01 * (math.Abs(float64(v)) - envelope)
			if envelope > math.Abs(float64(x[peak[m]])) || i == 0 {
				peak[m] = i
			}
		}
		t.Logf("mode %d: early %.2f, bright %.3f, lows last %.2f× the highs", m, early[m], bright[m], bass[m])
	}
	if early[room] < 2*early[hall] || early[room] < 2*early[plate] {
		t.Errorf("a room's first reflections do not stand out: %.2f against hall %.2f and plate %.2f", early[room], early[hall], early[plate])
	}
	if bright[plate] < 1.5*bright[hall] || bright[plate] < 1.3*bright[room] {
		t.Errorf("a plate is not the brightest: %.3f against room %.3f and hall %.3f", bright[plate], bright[room], bright[hall])
	}
	if bass[hall] < 1.2 || bass[hall] < 1.15*bass[plate] {
		t.Errorf("a hall's lows do not ring longest: %.2f against plate %.2f", bass[hall], bass[plate])
	}
}
