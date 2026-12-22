package effect

import (
	"math"
	"math/rand/v2"
	"testing"
)

// recorded makes plucked strings as dark as a guitar comes out of its pickups.
func recorded(samples []float32) []float32 {
	low := pole(500, 1)
	for i, v := range samples {
		samples[i], _ = low.Process(v)
		samples[i] *= 1.5
	}
	return samples
}

func TestSpeaker(t *testing.T) {
	kind := Find("speaker-cabinet")
	level := func(frequency float64, values map[string]float32) float64 {
		return at(settled(kind, frequency, 0.01, values), frequency)
	}
	for _, test := range []struct {
		what        string
		frequency   float64
		loud, quiet map[string]float32
		by          float64
	}{
		{"the centre is brighter than the edge", 4500, map[string]float32{"position": 0}, map[string]float32{"position": 100}, 6},
		{"lows swell close to the microphone", 110, map[string]float32{"distance": 1}, map[string]float32{"distance": 50}, 6},
		{"a condenser hears more highs than a ribbon", 8000, map[string]float32{"microphone": 1}, map[string]float32{"microphone": 2}, 6},
		{"a 1x15 goes deeper than a 1x8", 60, map[string]float32{"type": 4}, map[string]float32{"type": 0}, 12},
		{"a horn plays the highs that cones do not", 8000, map[string]float32{"type": 15}, map[string]float32{"type": 5}, 12},
		{"a broadcast microphone does not swell", 110, map[string]float32{"distance": 1}, map[string]float32{"distance": 1, "microphone": 3}, 6},
	} {
		if d := level(test.frequency, test.loud) - level(test.frequency, test.quiet); d < test.by {
			t.Errorf("%s: only by %.1f dB", test.what, d)
		}
	}
	if d := level(1000, nil) - level(12000, nil); d < 25 {
		t.Errorf("12 kHz is only %.1f dB under 1 kHz", d)
	}
	// every cabinet and microphone is about as loud as the guitar
	in := recorded(guitar(4, 82.4, 110, 146.8, 196, 246.9, 329.6))
	for b, name := range boxNames {
		for m, microphone := range microphoneNames {
			out := play(kind.New(), kind, in, with(kind, map[string]float32{"type": float32(b), "microphone": float32(m)}))
			if d := 20 * math.Log10(rootMeanSquare(out)/rootMeanSquare(in)); math.Abs(d) > 4 {
				t.Errorf("%s with a %s is %.1f dB louder than the guitar", name, microphone, d)
			}
		}
	}
}

// The amps and the cabinet sound the same in blocks of any size, and turning
// their knobs allocates nothing.
func TestAmplifierBlocks(t *testing.T) {
	names := []string{"speaker-cabinet"}
	for name := range gains {
		names = append(names, name)
	}
	in := guitar(1, 110, 196)
	var context Context
	for _, name := range names {
		kind := Find(name)
		knobs := kind.Defaults()
		want, got := play(kind.New(), kind, in, nil), append([]float32(nil), in...)
		block, random := kind.New(), rand.New(rand.NewPCG(7, 8))
		for n := 0; n < len(got); {
			m := min(1+random.IntN(MaxFrames), len(got)-n)
			block.Process(got[n:n+m], knobs, &context)
			n += m
		}
		for i := range want[:len(want)/Frames*Frames] {
			if d := math.Abs(float64(got[i] - want[i])); d > 1e-4 {
				t.Errorf("%s: frame %d is %.5f off", name, i, d)
				break
			}
		}
		samples := make([]float32, Frames)
		if allocations := testing.AllocsPerRun(100, func() {
			for i, parameter := range kind.Parameters {
				knobs[i] = parameter.Min + random.Float32()*(parameter.Max-parameter.Min)
			}
			block.Process(samples, knobs, &context)
		}); allocations > 0 {
			t.Errorf("%s allocates %v times a block", name, allocations)
		}
	}
}
