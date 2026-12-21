package effect

import (
	"math"
	"testing"
)

// sine returns seconds of a sine.
func sine(hz, amplitude, seconds float64) []float32 {
	x := make([]float32, int(seconds*Rate))
	for i := range x {
		x[i] = float32(amplitude * math.Sin(2*math.Pi*hz*float64(i)/Rate))
	}
	return x
}

// at returns the level in dB of the part of x at hz, which should hold a
// whole number of its periods.
func at(x []float32, hz float64) float64 {
	var re, im float64
	for i, v := range x {
		re += float64(v) * math.Cos(2*math.Pi*hz*float64(i)/Rate)
		im += float64(v) * math.Sin(2*math.Pi*hz*float64(i)/Rate)
	}
	return 20 * math.Log10(2*math.Hypot(re, im)/float64(len(x))+1e-15)
}

func rms(x []float32) float64 {
	var s float64
	for _, v := range x {
		s += float64(v) * float64(v)
	}
	return math.Sqrt(s / float64(len(x)))
}

// with returns the knobs of a kind at their defaults but those named.
func with(k *Kind, values map[string]float32) func(int, []float32) {
	return func(_ int, p []float32) {
		for i, param := range k.Params {
			if v, ok := values[param.Name]; ok {
				p[i] = v
			}
		}
	}
}

// settled plays a sine through a kind and returns the last half second.
func settled(k *Kind, hz, amplitude float64, values map[string]float32) []float32 {
	out := play(k.New(), k, sine(hz, amplitude, 1), with(k, values))
	return out[Rate/2:]
}

// The drives, switched on with their defaults, are about as loud as a clean
// guitar.
func TestLoudness(t *testing.T) {
	in := guitar(4, 82.4, 110, 146.8, 196, 246.9, 329.6)
	for _, name := range []string{"gate", "compressor", "boost", "overdrive", "distortion", "fuzz", "eq", "parametric"} {
		k := Find(name)
		count := 1
		for _, p := range k.Params {
			if p.Name == "clip" || p.Name == "voicing" && k.Group == "drive" {
				count = len(p.Choices)
			}
		}
		for c := range count {
			out := play(k.New(), k, in, func(_ int, p []float32) {
				for i, param := range k.Params {
					if param.Name == "clip" || param.Name == "voicing" {
						p[i] = float32(c)
					}
				}
			})
			if d := 20 * math.Log10(rms(out)/rms(in)); math.Abs(d) > 3 {
				t.Errorf("%s %d is %.1f dB louder than the guitar", name, c, d)
			}
		}
	}
}

// A drive at 5 kHz makes harmonics at 10, 15 and 20 kHz; what folds back
// lands on the other thousands. Above 20 kHz, which nobody hears,
// the oversampling lets some through. The hardest clippers at their most turn a
// sine at 5 kHz into a square, whose harmonics fall too slowly for four times
// the rate to keep them all 60 dB down.
func TestAliasing(t *testing.T) {
	for _, c := range []struct {
		kind   string
		values map[string]float32
		within float64
	}{
		{"boost", map[string]float32{"gain": 24}, 60},
		{"overdrive", nil, 60},
		{"distortion", nil, 60},
		{"fuzz", nil, 60},
		{"overdrive", map[string]float32{"drive": 100, "tone": 100}, 60},
		{"distortion", map[string]float32{"gain": 100, "tone": 100, "clip": 2}, 60},
		{"distortion", map[string]float32{"gain": 100, "tone": 100, "clip": 3}, 60},
		{"distortion", map[string]float32{"gain": 100, "tone": 100}, 55},
		{"fuzz", map[string]float32{"fuzz": 100, "tone": 100, "voicing": vintage}, 60},
		{"fuzz", map[string]float32{"fuzz": 100, "tone": 100, "voicing": sustain}, 50},
		{"fuzz", map[string]float32{"fuzz": 100, "tone": 100, "voicing": octave}, 60},
	} {
		k := Find(c.kind)
		out := settled(k, 5000, 0.25, c.values)
		top := max(at(out, 5000), at(out, 10000))
		worst, where := -200.0, 0
		for hz := 1000; hz < 20000; hz += 1000 {
			if hz%5000 != 0 {
				if l := at(out, float64(hz)); l > worst {
					worst, where = l, hz
				}
			}
		}
		if top-worst < c.within {
			t.Errorf("%s %v: an alias at %d Hz is %.1f dB under the note", c.kind, c.values, where, top-worst)
		}
	}
}

func harmonics(out []float32, hz float64) (second, third float64) {
	f := at(out, hz)
	return at(out, 2*hz) - f, at(out, 3*hz) - f
}

func TestOverdrive(t *testing.T) {
	k := Find("overdrive")
	// quietly, below the diodes, the lows pass at 1 and the mids rise: the	// hump; the tone takes the highs down
	g := func(hz float64) float64 { return at(settled(k, hz, 0.001, nil), hz) - at(sine(hz, 0.001, 0.5), hz) }
	low, mid, high := g(100), g(1000), g(8000)
	if mid-low < 10 || mid-high < 3 {
		t.Errorf("at 100 Hz, 1 kHz and 8 kHz it gives %.1f, %.1f and %.1f dB", low, mid, high)
	}
	// loud, it clips evenly: odd harmonics
	second, third := harmonics(settled(k, 500, 0.25, nil), 500)
	if third > -6 || third < -30 || second > -40 {
		t.Errorf("the 2nd and 3rd harmonics are %.1f and %.1f dB", second, third)
	}
}

func TestDistortion(t *testing.T) {
	k := Find("distortion")
	_, third := harmonics(settled(k, 200, 0.25, nil), 200)
	if third < -15 {
		t.Errorf("silicon: the 3rd harmonic is %.1f dB", third)
	}
	second, _ := harmonics(settled(k, 200, 0.25, map[string]float32{"clip": 1, "gain": 20}), 200)
	if second < -40 {
		t.Errorf("germanium clips unevenly, but the 2nd harmonic is %.1f dB", second)
	}
}

func TestFuzz(t *testing.T) {
	k := Find("fuzz")
	distortion := func(amplitude float64, values map[string]float32) float64 {
		out := settled(k, 200, amplitude, values)
		f := at(out, 200)
		var h float64
		for n := 2.0; n <= 7; n++ {
			h += math.Pow(10, (at(out, n*200)-f)/10)
		}
		return 10 * math.Log10(h)
	}
	// vintage cleans up as the guitar's volume goes down; sustain much less
	loud, soft := distortion(0.25, map[string]float32{"voicing": vintage}), distortion(0.02, map[string]float32{"voicing": vintage})
	if loud-soft < 15 {
		t.Errorf("vintage: the harmonics are %.1f dB loud and %.1f dB soft", loud, soft)
	}
	if s := distortion(0.02, map[string]float32{"voicing": sustain}); s < -20 {
		t.Errorf("sustain at a low volume still makes harmonics, but they are %.1f dB", s)
	}
	// starved of bias, vintage gates a quiet note
	starved := rms(settled(k, 200, 0.01, map[string]float32{"voicing": vintage, "bias": 0}))
	fed := rms(settled(k, 200, 0.01, map[string]float32{"voicing": vintage, "bias": 100}))
	if d := 20 * math.Log10(fed/starved); d < 12 {
		t.Errorf("a starved bias takes only %.1f dB off a quiet note", d)
	}
	// octave doubles the note
	out := settled(k, 200, 0.25, map[string]float32{"voicing": octave})
	if at(out, 400) < at(out, 200) {
		t.Errorf("octave: 400 Hz at %.1f dB is under 200 Hz at %.1f dB", at(out, 400), at(out, 200))
	}
}

// The lows below the crossover stay clean.
func TestCleanLows(t *testing.T) {
	k := Find("distortion")
	out := settled(k, 50, 0.25, map[string]float32{"lows": 300})
	if d := at(out, 50) - 20*math.Log10(0.25); math.Abs(d) > 0.5 {
		t.Errorf("50 Hz comes out at %.1f dB", d)
	}
	if _, third := harmonics(out, 50); third > -60 {
		t.Errorf("the 3rd harmonic of 50 Hz is %.1f dB", third)
	}
}

// Turning any knob from one end to the other makes no step larger than the// sound makes at either end.
func TestNoClicks(t *testing.T) {
	for _, name := range []string{"gate", "compressor", "boost", "overdrive", "distortion", "fuzz", "eq", "parametric"} {
		k := Find(name)
		for i, param := range k.Params {
			for _, ends := range [][2]float32{{param.Min, param.Max}, {param.Max, param.Min}} {
				in := sine(220, 0.25, 1.5)
				out := play(k.New(), k, in, func(n int, p []float32) {
					p[i] = ends[0]
					if n >= Rate/2 {
						p[i] = ends[1]
					}
				})
				before := steps(out[Rate/4 : Rate/2])
				during := steps(out[Rate/2 : Rate/2+Rate/5])
				after := steps(out[Rate : Rate+Rate/4])
				if during > 1.3*max(before, after)+1e-3 {
					t.Errorf("%s: turning %s from %v to %v makes a step of %.4f, against %.4f and %.4f", name, param.Name, ends[0], ends[1], during, before, after)
				}
			}
		}
	}
}

// steps returns the largest step between frames.
func steps(x []float32) float64 {
	var most float64
	for i := 1; i < len(x); i++ {
		most = max(most, math.Abs(float64(x[i]-x[i-1])))
	}
	return most
}
