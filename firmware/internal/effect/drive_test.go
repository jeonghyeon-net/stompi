package effect

import (
	"math"
	"testing"
)

var drives = []string{"boost", "overdrive", "distortion", "fuzz", "gold", "blues", "rodent", "metal", "chainsaw", "treble", "face",
	"octave-fuzz", "gated", "split", "tube", "crusher", "folder"}

func init() {
	setup("gated", "pitch", map[string]float32{"squeal": 70})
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
	out := play(k.New(), k, sine(hz, amplitude, Rate), with(k, values))
	return out[Rate/2:]
}

// The drives, switched on with their defaults, are about as loud as a clean
// guitar.
func TestLoudness(t *testing.T) {
	in := guitar(4, 82.4, 110, 146.8, 196, 246.9, 329.6)
	for _, name := range append([]string{"noise-gate", "compressor", "graphic-equalizer", "parametric-equalizer"}, drives...) {
		k := Find(name)
		count := 1
		for _, p := range k.Params {
			if len(p.Choices) > 0 && k.Group == "drive" {
				count = len(p.Choices)
			}
		}
		for c := range count {
			out := play(k.New(), k, in, func(_ int, p []float32) {
				for i, param := range k.Params {
					if len(param.Choices) > 0 && k.Group == "drive" {
						p[i] = float32(c)
					}
				}
			})
			d := 20 * math.Log10(rootMeanSquare(out)/rootMeanSquare(in))
			if *table {
				t.Logf("%s %d: %.1f dB", name, c, d)
			}
			if math.Abs(d) > 3 {
				t.Errorf("%s %d is %.1f dB louder than the guitar", name, c, d)
			}
		}
	}
}

// A drive at 5 kHz makes harmonics at 10, 15 and 20 kHz; what folds back
// lands on the other thousands. Above 20 kHz, which nobody hears,
// the oversampling lets some through.
func TestAliasing(t *testing.T) {
	for _, name := range drives {
		if name == "crusher" {
			continue // it folds back on purpose
		}
		k := Find(name)
		most := map[string]float32{"lows": 30, "blend": 0, "level": 0, "slew": 0, "filter": 0, "input": 0, "starve": 0, "squeal": 0, "gate": -48,
			// with what the EQ after the clipping lifts at its middle
			"low": 44, "high": 29, "bass": 0, "treble": 0, "middle": 0, "tone": 50}
		for _, p := range k.Params {
			if _, ok := most[p.Name]; !ok {
				most[p.Name] = p.Max
			}
		}
		for _, values := range []map[string]float32{nil, most} {
			out := settled(k, 5000, 0.25, values)
			top := max(at(out, 5000), at(out, 10000))
			worst, where := -200.0, 0
			for hz := 1000; hz < 20000; hz += 1000 {
				if hz%5000 != 0 {
					if l := at(out, float64(hz)); l > worst {
						worst, where = l, hz
					}
				}
			}
			if *table {
				t.Logf("%s: an alias at %d Hz is %.1f dB under the note", name, where, top-worst)
			}
			if top-worst < 60 {
				t.Errorf("%s %v: an alias at %d Hz is %.1f dB under the note", name, values, where, top-worst)
			}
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
	g := func(hz float64) float64 { return at(settled(k, hz, 0.001, nil), hz) - at(sine(hz, 0.001, Rate/2), hz) }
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

// dirt is the level in dB of the harmonics of a 200 Hz note against it.
func dirt(k *Kind, amplitude float64, values map[string]float32) float64 {
	out := settled(k, 200, amplitude, values)
	f := at(out, 200)
	var h float64
	for n := 2.0; n <= 7; n++ {
		h += math.Pow(10, (at(out, n*200)-f)/10)
	}
	return 10 * math.Log10(h)
}

func TestFace(t *testing.T) {
	k := Find("face")
	// it cleans up as the guitar's volume goes down, unlike the sustain fuzz
	if loud, soft := dirt(k, 0.25, nil), dirt(k, 0.01, nil); loud-soft < 15 {
		t.Errorf("the harmonics are %.1f dB loud and %.1f dB soft", loud, soft)
	}
	if s := dirt(Find("fuzz"), 0.02, nil); s < -20 {
		t.Errorf("the sustain fuzz at a low volume still makes harmonics, but they are %.1f dB", s)
	}
	// starved of bias, it gates a quiet note
	starved := rootMeanSquare(settled(k, 200, 0.01, map[string]float32{"bias": 0}))
	fed := rootMeanSquare(settled(k, 200, 0.01, map[string]float32{"bias": 100}))
	if d := 20 * math.Log10(fed/starved); d < 12 {
		t.Errorf("a starved bias takes only %.1f dB off a quiet note", d)
	}
}

func TestOctafuzz(t *testing.T) {
	out := settled(Find("octave-fuzz"), 200, 0.25, nil)
	if d := at(out, 400) - at(out, 200); d < 20 {
		t.Errorf("the octave is only %.1f dB over the note", d)
	}
}

// The squeal sings with a note and never without one, not even over the hiss of
// a guitar at rest.
func TestVelcro(t *testing.T) {
	k := Find("gated")
	in := append(sine(110, 0.25, Rate), make([]float32, Rate)...)
	for i := range in {
		in[i] += 1e-4 * float32(math.Sin(float64(i*i)))
	}
	out := play(k.New(), k, in, with(k, map[string]float32{"squeal": 100}))
	if note, rest := rootMeanSquare(out[Rate/2:Rate]), peak(out[Rate+Rate/2:]); note < 0.02 || rest > 1e-4 {
		t.Errorf("it plays at %.3f and rests at %.6f", note, rest)
	}
}

// A loud note sags the supply of the tube and blooms back after it.
func TestTube(t *testing.T) {
	k := Find("tube")
	quiet, loud := sine(220, 0.02, Rate), sine(220, 0.4, Rate/2)
	out := play(k.New(), k, append(append(append([]float32(nil), quiet...), loud...), quiet...), with(k, map[string]float32{"sag": 100}))
	before, just, later := rootMeanSquare(out[Rate/2:Rate]), rootMeanSquare(out[3*Rate/2+Rate/50:3*Rate/2+Rate/10]), rootMeanSquare(out[2*Rate:])
	if 20*math.Log10(before/just) < 6 || 20*math.Log10(later/just) < 3 {
		t.Errorf("a quiet note is at %.4f, just after a loud one %.4f, and then %.4f", before, just, later)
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
	for _, name := range append([]string{"noise-gate", "compressor", "graphic-equalizer", "parametric-equalizer"}, drives...) {
		k := Find(name)
		for i, param := range k.Params {
			for _, ends := range [][2]float32{{param.Min, param.Max}, {param.Max, param.Min}} {
				in := sine(220, 0.25, int(1.5*Rate))
				out := play(k.New(), k, in, func(n int, p []float32) {
					p[i] = ends[0]
					if n >= Rate/2 {
						p[i] = ends[1]
					}
				})
				// the settings on the way may be louder than both ends, and a note
				// that starts louder than it goes on
				start := append(make([]float32, Rate/4), in[:Rate/2]...)
				most := max(steps(out[Rate/4:Rate/2]), steps(out[Rate:Rate+Rate/4]))
				for _, way := range []float32{0.1, 0.25, 0.5, 0.75, 0.9} {
					still := play(k.New(), k, start, func(_ int, p []float32) {
						p[i] = ends[0] + way*(ends[1]-ends[0])
						if param.Log {
							p[i] = ends[0] * float32(math.Pow(float64(ends[1]/ends[0]), float64(way)))
						}
					})
					most = max(most, steps(still))
				}
				if during := steps(out[Rate/2 : Rate/2+Rate/5]); during > 1.3*most+1e-3 {
					t.Errorf("%s: turning %s from %v to %v makes a step of %.4f, against %.4f", name, param.Name, ends[0], ends[1], during, most)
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
