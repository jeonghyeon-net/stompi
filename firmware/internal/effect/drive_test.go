package effect

import (
	"maps"
	"math"
	"slices"
	"testing"
)

var drives = []string{"boost", "overdrive", "distortion", "fuzz", "gold", "blues", "rodent", "metal", "chainsaw", "treble", "face",
	"octave-fuzz", "gated", "split", "tube", "crusher", "folder"}

func init() {
	setup("gated", "pitch", map[string]float32{"squeal": 70})
	setup("metal", "middle-frequency", map[string]float32{"middle": -12})
}

// at returns the level in dB of the part of a sound at a frequency, which
// should hold a whole number of its periods.
func at(samples []float32, frequency float64) float64 {
	var real, imaginary float64
	for i, v := range samples {
		real += float64(v) * math.Cos(2*math.Pi*frequency*float64(i)/Rate)
		imaginary += float64(v) * math.Sin(2*math.Pi*frequency*float64(i)/Rate)
	}
	return 20 * math.Log10(2*math.Hypot(real, imaginary)/float64(len(samples))+1e-15)
}

// with returns the knobs of a kind at their defaults but those named.
func with(kind *Kind, values map[string]float32) func(int, []float32) {
	return func(_ int, knobs []float32) {
		for i, parameter := range kind.Parameters {
			if v, ok := values[parameter.Name]; ok {
				knobs[i] = v
			}
		}
	}
}

// settled plays a sine through a kind and returns the last half second.
func settled(kind *Kind, frequency, amplitude float64, values map[string]float32) []float32 {
	out := play(kind.New(), kind, sine(frequency, amplitude, Rate), with(kind, values))
	return out[Rate/2:]
}

// The drives, switched on with their defaults, are a little louder than a clean
// guitar while it is played, and never quieter; the other kinds are as loud.
func TestLoudness(t *testing.T) {
	in := guitar(4, 82.4, 110, 146.8, 196, 246.9, 329.6)
	dull := pole(300, 1) // as pickups and strings are
	for i, v := range in {
		in[i], _ = dull.Process(v)
	}
	level := float32(0.057 / loudHalf(in)) // as a real one
	for i := range in {
		in[i] *= level
	}
	for _, name := range append([]string{"noise-gate", "compressor", "graphic-equalizer", "parametric-equalizer"}, drives...) {
		kind := Find(name)
		count := 1
		for _, parameter := range kind.Parameters {
			if len(parameter.Choices) > 0 && kind.Group == "drive" {
				count = len(parameter.Choices)
			}
		}
		for c := range count {
			out := play(kind.New(), kind, in, func(_ int, knobs []float32) {
				for i, parameter := range kind.Parameters {
					if len(parameter.Choices) > 0 && kind.Group == "drive" {
						knobs[i] = float32(c)
					}
				}
			})
			difference := 20 * math.Log10(loudHalf(out)/loudHalf(in))
			if *table {
				t.Logf("%s %d: %.1f dB", name, c, difference)
			}
			least, most := -3.0, 3.0
			if kind.Group == "drive" {
				least, most = -0.5, 5.5
			}
			if difference < least || difference > most {
				t.Errorf("%s %d is %.1f dB louder than the guitar", name, c, difference)
			}
		}
	}
}

// loudHalf is how loud the louder half of a sound is, by tenths of a second.
func loudHalf(samples []float32) float64 {
	var power []float64
	for at := 0; at+Rate/10 <= len(samples); at += Rate / 10 {
		level := rootMeanSquare(samples[at : at+Rate/10])
		power = append(power, level*level)
	}
	slices.Sort(power)
	power = power[len(power)/2:]
	var sum float64
	for _, v := range power {
		sum += v
	}
	return math.Sqrt(sum / float64(len(power)))
}

// quietened are the knobs of the drives that add sounds of their own, without them.
var quietened = map[string]map[string]float32{"plasma": {"crackle": 0}, "feedback-drive": {"feedback": 0}}

// A drive at 5 kHz makes harmonics at 10, 15 and 20 kHz; what folds back
// lands on the other thousands. Above 20 kHz, which nobody hears,
// the oversampling lets some through.
func TestAliasing(t *testing.T) {
	for _, name := range drives {
		if name == "crusher" {
			continue // it folds back on purpose
		}
		kind := Find(name)
		most := map[string]float32{"lows": 30, "blend": 0, "level": 0, "slew": 0, "filter": 0, "input": 0, "starve": 0, "squeal": 0, "gate": -48,
			// with what the equalizer after the clipping lifts at its middle
			"low": 44, "high": 29, "bass": 0, "treble": 0, "middle": 0, "tone": 50}
		for _, parameter := range kind.Parameters {
			if _, ok := most[parameter.Name]; !ok {
				most[parameter.Name] = parameter.Max
			}
		}
		for _, values := range []map[string]float32{{}, most} {
			values = maps.Clone(values)
			maps.Copy(values, quietened[name])
			out := settled(kind, 5000, 0.25, values)
			top := max(at(out, 5000), at(out, 10000))
			worst, where := -200.0, 0
			for frequency := 1000; frequency < 20000; frequency += 1000 {
				if frequency%5000 != 0 {
					if l := at(out, float64(frequency)); l > worst {
						worst, where = l, frequency
					}
				}
			}
			if *table {
				t.Logf("%s: an alias at %d Hz is %.1f dB under the note", name, where, top-worst)
			}
			least := 60.0
			if name == "rodent" || name == "biting-fuzz" || name == "recorder-drive" {
				least = 45 // their resonance lifts what folds back below, and they take the note down
			}
			if top-worst < least {
				t.Errorf("%s %v: an alias at %d Hz is %.1f dB under the note", name, values, where, top-worst)
			}
		}
	}
}

func harmonics(out []float32, frequency float64) (second, third float64) {
	f := at(out, frequency)
	return at(out, 2*frequency) - f, at(out, 3*frequency) - f
}

func TestOverdrive(t *testing.T) {
	kind := Find("overdrive")
	// quietly, below the diodes, the lows pass at 1 and the middles rise: the
	// // hump; the tone takes the highs down
	gain := func(frequency float64) float64 {
		return at(settled(kind, frequency, 0.001, nil), frequency) - at(sine(frequency, 0.001, Rate/2), frequency)
	}
	low, middle, high := gain(100), gain(1000), gain(8000)
	if middle-low < 10 || middle-high < 3 {
		t.Errorf("at 100 Hz, 1 kHz and 8 kHz it gives %.1f, %.1f and %.1f dB", low, middle, high)
	}
	// loud, it clips evenly: odd harmonics
	second, third := harmonics(settled(kind, 500, 0.25, nil), 500)
	if third > -6 || third < -30 || second > -40 {
		t.Errorf("the 2nd and 3rd harmonics are %.1f and %.1f dB", second, third)
	}
}

func TestDistortion(t *testing.T) {
	kind := Find("distortion")
	_, third := harmonics(settled(kind, 200, 0.25, nil), 200)
	if third < -15 {
		t.Errorf("silicon: the 3rd harmonic is %.1f dB", third)
	}
	second, _ := harmonics(settled(kind, 200, 0.25, map[string]float32{"clip": 1, "gain": 20}), 200)
	if second < -40 {
		t.Errorf("germanium clips unevenly, but the 2nd harmonic is %.1f dB", second)
	}
}

// dirt is the level in dB of the harmonics of a 200 Hz note against it.
func dirt(kind *Kind, amplitude float64, values map[string]float32) float64 {
	out := settled(kind, 200, amplitude, values)
	f := at(out, 200)
	var h float64
	for n := 2.0; n <= 7; n++ {
		h += math.Pow(10, (at(out, n*200)-f)/10)
	}
	return 10 * math.Log10(h)
}

func TestFace(t *testing.T) {
	kind := Find("face")
	// it cleans up as the guitar's volume goes down, unlike the sustain fuzz
	if loud, soft := dirt(kind, 0.25, nil), dirt(kind, 0.01, nil); loud-soft < 15 {
		t.Errorf("the harmonics are %.1f dB loud and %.1f dB soft", loud, soft)
	}
	if s := dirt(Find("fuzz"), 0.02, map[string]float32{"middles": 60}); s < -20 {
		t.Errorf("the sustain fuzz at a low volume still makes harmonics, but they are %.1f dB", s)
	}
	// starved of bias, it gates a quiet note
	starved := rootMeanSquare(settled(kind, 200, 0.01, map[string]float32{"bias": 0}))
	fed := rootMeanSquare(settled(kind, 200, 0.01, map[string]float32{"bias": 100}))
	if d := 20 * math.Log10(fed/starved); d < 12 {
		t.Errorf("a starved bias takes only %.1f dB off a quiet note", d)
	}
}

func TestOctaveFuzz(t *testing.T) {
	out := settled(Find("octave-fuzz"), 200, 0.25, nil)
	if d := at(out, 400) - at(out, 200); d < 20 {
		t.Errorf("the octave is only %.1f dB over the note", d)
	}
}

// The squeal sings with a note and never without one, not even over the hiss of
// a guitar at rest.
func TestVelcro(t *testing.T) {
	kind := Find("gated")
	in := append(sine(110, 0.25, Rate), make([]float32, Rate)...)
	for i := range in {
		in[i] += 1e-4 * float32(math.Sin(float64(i*i)))
	}
	out := play(kind.New(), kind, in, with(kind, map[string]float32{"squeal": 100}))
	if note, rest := rootMeanSquare(out[Rate/2:Rate]), peak(out[Rate+Rate/2:]); note < 0.02 || rest > 1e-4 {
		t.Errorf("it plays at %.3f and rests at %.6f", note, rest)
	}
}

// A loud note sags the supply of the tube and blooms back after it.
func TestTube(t *testing.T) {
	kind := Find("tube")
	quiet, loud := sine(220, 0.02, Rate), sine(220, 0.4, Rate/2)
	out := play(kind.New(), kind, append(append(append([]float32(nil), quiet...), loud...), quiet...), with(kind, map[string]float32{"sag": 100}))
	before, just, later := rootMeanSquare(out[Rate/2:Rate]), rootMeanSquare(out[3*Rate/2+Rate/50:3*Rate/2+Rate/10]), rootMeanSquare(out[2*Rate:])
	if 20*math.Log10(before/just) < 6 || 20*math.Log10(later/just) < 3 {
		t.Errorf("a quiet note is at %.4f, just after a loud one %.4f, and then %.4f", before, just, later)
	}
}

// The lows below the crossover stay clean.
func TestCleanLows(t *testing.T) {
	kind := Find("distortion")
	out := settled(kind, 50, 0.25, map[string]float32{"lows": 300})
	if d := at(out, 50) - 20*math.Log10(0.25); math.Abs(d) > 0.5 {
		t.Errorf("50 Hz comes out at %.1f dB", d)
	}
	if _, third := harmonics(out, 50); third > -60 {
		t.Errorf("the 3rd harmonic of 50 Hz is %.1f dB", third)
	}
}

// Turning any knob from one end to the other makes no step larger than the//
// sound makes at either end.
func TestNoClicks(t *testing.T) {
	for _, name := range append([]string{"noise-gate", "compressor", "graphic-equalizer", "parametric-equalizer"}, drives...) {
		kind := Find(name)
		for i, parameter := range kind.Parameters {
			for _, ends := range [][2]float32{{parameter.Min, parameter.Max}, {parameter.Max, parameter.Min}} {
				in := sine(220, 0.25, int(1.5*Rate))
				out := play(kind.New(), kind, in, func(frame int, knobs []float32) {
					knobs[i] = ends[0]
					if frame >= Rate/2 {
						knobs[i] = ends[1]
					}
				})
				// the settings on the way may be louder than both ends, and a note
				// that starts louder than it goes on
				start := append(make([]float32, Rate/4), in[:Rate/2]...)
				most := max(steps(out[Rate/4:Rate/2]), steps(out[Rate:Rate+Rate/4]))
				for _, way := range []float32{0.1, 0.25, 0.5, 0.75, 0.9} {
					still := play(kind.New(), kind, start, func(_ int, knobs []float32) {
						knobs[i] = ends[0] + way*(ends[1]-ends[0])
						if parameter.Log {
							knobs[i] = ends[0] * float32(math.Pow(float64(ends[1]/ends[0]), float64(way)))
						}
					})
					most = max(most, steps(still))
				}
				if during := steps(out[Rate/2 : Rate/2+Rate/5]); during > 1.3*most+1e-3 {
					t.Errorf("%s: turning %s from %v to %v makes a step of %.4f, against %.4f", name, parameter.Name, ends[0], ends[1], during, most)
				}
			}
		}
	}
}

// steps returns the largest step between frames.
func steps(samples []float32) float64 {
	var most float64
	for i := 1; i < len(samples); i++ {
		most = max(most, math.Abs(float64(samples[i]-samples[i-1])))
	}
	return most
}
