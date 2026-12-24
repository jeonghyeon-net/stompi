package effect

import (
	"math"
	"testing"
)

// The cut that Thompson and others measured on the original for DAFx26 (CC BY 4.0), whose
// ratio of 4:1 begins at -23 dB, and whose bursts of 1 kHz stand at -6 dB.
func TestCompressorCurve(t *testing.T) {
	for ratio, measured := range map[float32][6]float64{
		2: {3.37, 5.34, 7.56, 9.98, 12.39, 14.28}, 4: {0.8, 3.41, 6.23, 9.18, 12.24, 15.38}, 10: {0, 0.79, 4.4, 8.06, 11.73, 15.43},
	} {
		for i, want := range measured {
			level := float64(4*i - 22)
			amplitude := math.Pow(10, level/20)
			out := settled(Find("compressor"), 1000, amplitude, map[string]float32{"threshold": -23, "ratio": ratio, "attack": 0.1, "release": 1200, "makeup": 0})
			if got := level - 20*math.Log10(peak(out)); math.Abs(got-want) > 0.4 {
				t.Errorf("%v:1 takes %.2f dB off a sine at %v dB, not %.2f", ratio, got, level, want)
			}
		}
	}
}

func TestCompressorTimes(t *testing.T) {
	burst := sine(1000, 0.501, 4.5*Rate)
	for i := range burst {
		if i >= Rate {
			burst[i] = 0
		}
	}
	for _, test := range []struct {
		ratio, attack, release, automatic float32
		pressed                           [4]float64 // 2, 5, 20 and 100 ms after it began
		left                              [5]float64 // 20, 50, 200, 800 and 2500 ms after it ended
	}{
		{4, 1, 100, 0, [4]float64{8.44, 10.54, 11.51, 11.54}, [5]float64{9.41, 6.9, 1.49, 0.01, 0}},
		{4, 30, 100, 0, [4]float64{0.72, 1.65, 4.48, 7.32}, [5]float64{6.1, 4.48, 0.97, 0.01, 0}},
		{4, 3, 100, 1, [4]float64{5.03, 7.84, 10.18, 10.46}, [5]float64{10, 8.84, 7.37, 6.39, 4.38}},
		{2, 30, 1200, 0, [4]float64{0.25, 0.63, 2.25, 6.72}, [5]float64{9.15, 8.62, 6.36, 1.92, 0.07}},
		{10, 3, 600, 0, [4]float64{7.27, 9.77, 11.19, 11.3}, [5]float64{10.48, 9.36, 5.33, 0.59, 0}},
	} {
		kind, compressor, cut := Find("compressor"), &compressor{}, make([]float32, 0, len(burst))
		knobs, gains := kind.Defaults(), make([]float32, Frames)
		knobs[0], knobs[1], knobs[3], knobs[4], knobs[8] = -23, test.ratio, test.attack, test.release, test.automatic
		for from := 0; from < len(burst); from += Frames {
			key := burst[from : from+Frames]
			compressor.gains(gains, key, key, knobs)
			cut = append(cut, compressor.control[:Frames]...)
		}
		check := func(when string, milliseconds, want float64) {
			// over a wave, as the ripple is not told
			at, got := int(milliseconds*Rate/1000), 0.0
			for _, v := range cut[at-Rate/2000 : at+Rate/2000] {
				got -= float64(v) / (Rate / 1000)
			}
			if math.Abs(got-want) > 0.4 {
				t.Errorf("%v: %v ms %s it takes off %.2f dB, not %.2f", test, milliseconds, when, got, want)
			}
		}
		for i, milliseconds := range [4]float64{2, 5, 20, 100} {
			check("from the start", milliseconds, test.pressed[i])
		}
		for i, milliseconds := range [5]float64{20, 50, 200, 800, 2500} {
			check("from the start", 1000+milliseconds, test.left[i])
		}
	}
}
