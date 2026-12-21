package effect

import (
	"math"
	"testing"
)

// reverbResponse returns what a reverb makes of a click, wet only.
func reverbResponse(mode, decay float32, seconds float64) []float32 {
	k := Find("reverb")
	in := make([]float32, int(seconds*Rate))
	in[0] = 1
	return playWith(k, k.New(), in, 120, map[string]float32{"mode": mode, "decay": decay, "mix": 100, "pre": 0, "low": 20, "high": 16000})
}

// rt60 measures how long a response takes to fall by 60 dB, from the fall
// between -5 and -35 dB of what is left of its energy (Schroeder).
func rt60(x []float32) float64 {
	left := make([]float64, len(x)+1)
	for i := len(x) - 1; i >= 0; i-- {
		left[i] = left[i+1] + float64(x[i])*float64(x[i])
	}
	at := func(db float64) int {
		i := 0
		for i < len(x) && 10*math.Log10(left[i]/left[0]) > db {
			i++
		}
		return i
	}
	return 2 * float64(at(-35)-at(-5)) / Rate
}

func TestReverbDecay(t *testing.T) {
	for mode := range 3 {
		for _, decay := range []float32{0.5, 2, 6} {
			got := rt60(reverbResponse(float32(mode), decay, 4*float64(decay)+1))
			if math.Abs(got/float64(decay)-1) > 0.3 {
				t.Errorf("mode %d with a decay of %v s falls by 60 dB in %.2f s", mode, decay, got)
			}
		}
	}
}

// TestReverbIsDense checks the tail for the faults of a reverb: too few
// echoes, heard as flutter, and echoes that come back at one period, heard
// as a metallic ring.
func TestReverbIsDense(t *testing.T) {
	for mode := range 3 {
		x := reverbResponse(float32(mode), 3, 1)
		// normalized echo density of Abel and Huang: the share of frames
		// further than a deviation from 0 in a window, against a Gaussian's
		const window = Rate / 50
		for from := Rate / 5; from+window <= Rate*6/10; from += window {
			var sum float64
			for _, v := range x[from : from+window] {
				sum += float64(v) * float64(v)
			}
			deviation := math.Sqrt(sum / window)
			outside := 0
			for _, v := range x[from : from+window] {
				if math.Abs(float64(v)) > deviation {
					outside++
				}
			}
			if d := float64(outside) / window / 0.3173; d < 0.75 {
				t.Errorf("mode %d at %d ms has an echo density of %.2f", mode, from*1000/Rate, d)
			}
		}
		// periodic peaks: the tail against itself a period later
		tail := x[Rate/5 : Rate*8/10]
		n := len(tail) - Rate/10
		var energy float64
		for _, v := range tail[:n] {
			energy += float64(v) * float64(v)
		}
		for lag := Rate / 1000; lag < Rate/10; lag++ {
			var c float64
			for i := range n {
				c += float64(tail[i]) * float64(tail[i+lag])
			}
			if c /= energy; c > 0.3 {
				t.Errorf("mode %d repeats itself every %.1f ms (%.2f)", mode, float64(lag)*1000/Rate, c)
				break
			}
		}
	}
}

func TestReverbLevel(t *testing.T) {
	k := Find("reverb")
	in := guitar(4, 82.4, 110, 146.8, 196, 246.9, 329.6)
	for mode := range 3 {
		out := playWith(k, k.New(), in, 120, map[string]float32{"mode": float32(mode), "mix": 100})
		ratio := rootMeanSquare(out) / rootMeanSquare(in)
		t.Logf("mode %d: wet against dry %.1f dB", mode, 20*math.Log10(ratio))
		if ratio < 0.5 || ratio > 1.5 {
			t.Errorf("mode %d: wet against dry %.1f dB", mode, 20*math.Log10(ratio))
		}
	}
}

func rootMeanSquare(x []float32) float64 {
	var s float64
	for _, v := range x {
		s += float64(v) * float64(v)
	}
	return math.Sqrt(s / float64(len(x)))
}
