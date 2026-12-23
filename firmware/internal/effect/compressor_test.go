package effect

import (
	"math"
	"testing"
)

func TestCompressorCurve(t *testing.T) {
	kind := Find("compressor")
	values := map[string]float32{"threshold": -20, "ratio": 4, "knee": 0, "attack": 1, "release": 1000, "makeup": 0}
	for _, decibels := range []float64{-40, -25, -20, -10, 0} {
		amplitude := math.Pow(10, decibels/20)
		out := settled(kind, 1000, amplitude, values)
		want := decibels
		if decibels > -20 {
			want = -20 + (decibels+20)/4
		}
		if got := 20 * math.Log10(peak(out)); math.Abs(got-want) > 0.3 {
			t.Errorf("a sine peaking at %v dB comes out at %.2f dB, not %.2f", decibels, got, want)
		}
	}
	// the knee begins at the threshold and rounds the corner: half way through, it
	// takes off an eighth of the knee times 1 - 1/ratio
	values["knee"] = 12
	out := settled(kind, 1000, math.Pow(10, -14.0/20), values)
	if got, want := 20*math.Log10(peak(out)), -14-12.0/8*(1-1.0/4); math.Abs(got-want) > 0.3 {
		t.Errorf("in the knee: %.2f dB, not %.2f", got, want)
	}
}

func TestCompressorTimes(t *testing.T) {
	kind := Find("compressor")
	block := kind.New()
	compressor := block.(*link).leveller.(*compressor)
	// a sine that steps from -40 dB to 0 dB, which the threshold at -20 dB and
	// a ratio of 20 take 19 dB off, then back
	in := sine(3000, 1, 2*Rate)
	for i := range in {
		if i < Rate/2 || i >= Rate {
			in[i] *= 0.01
		}
	}
	var cut []float32
	values := map[string]float32{"threshold": -20, "ratio": 20, "knee": 0, "attack": 10, "release": 200}
	play(block, kind, in, func(frame int, knobs []float32) {
		with(kind, values)(frame, knobs)
		cut = append(cut, compressor.cut.now)
	})
	final := float32(19)
	crossing := func(from int, above bool, level float32) float64 {
		for n := from / Frames; n < len(cut); n++ {
			if cut[n] >= level == above {
				return float64(n*Frames-from) / Rate * 1000
			}
		}
		return math.Inf(1)
	}
	if milliseconds := crossing(Rate/2, true, final*(1-1/math.E)); math.Abs(milliseconds-10) > 1.5 {
		t.Errorf("it takes %.1f ms, not 10, to reach 63%% of its cut", milliseconds)
	}
	if milliseconds := crossing(Rate, false, final/math.E); math.Abs(milliseconds-210) > 20 {
		t.Errorf("it takes %.1f ms, not about 210, to let go of 63%% of its cut", milliseconds)
	}
}
