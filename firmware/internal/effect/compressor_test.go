package effect

import (
	"math"
	"testing"
)

func TestCompressorCurve(t *testing.T) {
	k := Find("compressor")
	values := map[string]float32{"threshold": -20, "ratio": 4, "knee": 0, "attack": 1, "release": 1000, "makeup": 0}
	for _, db := range []float64{-40, -25, -20, -10, 0} {
		amplitude := math.Pow(10, db/20)
		out := settled(k, 1000, amplitude, values)
		want := db
		if db > -20 {
			want = -20 + (db+20)/4
		}
		if got := 20 * math.Log10(peak(out)); math.Abs(got-want) > 0.3 {
			t.Errorf("a sine peaking at %v dB comes out at %.2f dB, not %.2f", db, got, want)
		}
	}
	// the knee rounds the corner: at the threshold, it takes off an eighth
	// of the knee times 1 - 1/ratio
	values["knee"] = 12
	out := settled(k, 1000, 0.1, values)
	if got, want := 20*math.Log10(peak(out)), -20-12.0/8*(1-1.0/4); math.Abs(got-want) > 0.3 {
		t.Errorf("in the knee: %.2f dB, not %.2f", got, want)
	}
}

func TestCompressorTimes(t *testing.T) {
	k := Find("compressor")
	b := k.New()
	c := b.(*link).leveller.(*compressor)
	// a sine that steps from -40 dB to 0 dB, which the threshold at -20 dB and a ratio
	// of 20 take 19 dB off, then back
	in := sine(3000, 1, 2*Rate)
	for i := range in {
		if i < Rate/2 || i >= Rate {
			in[i] *= 0.01
		}
	}
	var cut []float32
	values := map[string]float32{"threshold": -20, "ratio": 20, "knee": 0, "attack": 10, "release": 200}
	play(b, k, in, func(n int, p []float32) {
		with(k, values)(n, p)
		cut = append(cut, c.cut.now)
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
	if ms := crossing(Rate/2, true, final*(1-1/math.E)); math.Abs(ms-10) > 1.5 {
		t.Errorf("it takes %.1f ms, not 10, to reach 63%% of its cut", ms)
	}
	if ms := crossing(Rate, false, final/math.E); math.Abs(ms-210) > 20 {
		t.Errorf("it takes %.1f ms, not about 210, to let go of 63%% of its cut", ms)
	}
}
