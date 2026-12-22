package effect

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestSpeaker(t *testing.T) {
	k := Find("speaker-cabinet")
	level := func(hz float64, values map[string]float32) float64 { return at(settled(k, hz, 0.01, values), hz) }
	for _, c := range []struct {
		what        string
		hz          float64
		loud, quiet map[string]float32
		by          float64
	}{
		{"the centre is brighter than the edge", 4500, map[string]float32{"position": 0}, map[string]float32{"position": 100}, 6},
		{"lows swell close to the microphone", 110, map[string]float32{"distance": 1}, map[string]float32{"distance": 50}, 6},
		{"a condenser hears more highs than a ribbon", 8000, map[string]float32{"microphone": 1}, map[string]float32{"microphone": 2}, 6},
		{"a 1x15 goes deeper than a 1x8", 60, map[string]float32{"type": 4}, map[string]float32{"type": 0}, 12},
	} {
		if d := level(c.hz, c.loud) - level(c.hz, c.quiet); d < c.by {
			t.Errorf("%s: only by %.1f dB", c.what, d)
		}
	}
	if d := level(1000, nil) - level(12000, nil); d < 25 {
		t.Errorf("12 kHz is only %.1f dB under 1 kHz", d)
	}
	// every cabinet and microphone is about as loud as the guitar
	in := guitar(4, 82.4, 110, 146.8, 196, 246.9, 329.6)
	for b, name := range boxNames {
		for m, mic := range micNames {
			out := play(k.New(), k, in, with(k, map[string]float32{"type": float32(b), "microphone": float32(m)}))
			if d := 20 * math.Log10(rootMeanSquare(out)/rootMeanSquare(in)); math.Abs(d) > 3 {
				t.Errorf("%s with a %s is %.1f dB louder than the guitar", name, mic, d)
			}
		}
	}
}

// The amps and the cabinet sound the same in blocks of any size, and turning
// their knobs allocates nothing.
func TestAmpBlocks(t *testing.T) {
	names := []string{"speaker-cabinet"}
	for name := range gains {
		names = append(names, name)
	}
	in := guitar(1, 110, 196)
	var ctx Context
	for _, name := range names {
		k := Find(name)
		p := k.Defaults()
		want, got := play(k.New(), k, in, nil), append([]float32(nil), in...)
		b, r := k.New(), rand.New(rand.NewPCG(7, 8))
		for n := 0; n < len(got); {
			m := min(1+r.IntN(MaxFrames), len(got)-n)
			b.Process(got[n:n+m], p, &ctx)
			n += m
		}
		for i := range want[:len(want)/Frames*Frames] {
			if d := math.Abs(float64(got[i] - want[i])); d > 1e-4 {
				t.Errorf("%s: frame %d is %.5f off", name, i, d)
				break
			}
		}
		x := make([]float32, Frames)
		if n := testing.AllocsPerRun(100, func() {
			for i, param := range k.Params {
				p[i] = param.Min + r.Float32()*(param.Max-param.Min)
			}
			b.Process(x, p, &ctx)
		}); n > 0 {
			t.Errorf("%s allocates %v times a block", name, n)
		}
	}
}
