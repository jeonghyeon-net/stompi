package effect

import (
	"maps"
	"math"
	"math/rand/v2"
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
	return number(20 * math.Log10(2*math.Hypot(real, imaginary)/float64(len(samples))+1e-15))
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
				if name == "chainsaw" {
					most = 7.5 // so thin that an amp takes that away again
				}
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
// lands on the other thousands, and that of the highest note of a guitar on the other
// hundreds. Above 20 kHz, which nobody hears, the oversampling lets some through.
func TestAliasing(t *testing.T) {
	for _, name := range drives {
		if name == "crusher" {
			continue // it folds back on purpose
		}
		kind := Find(name)
		most := map[string]float32{"lows": 30, "blend": 100, "level": 0, "slew": 0, "filter": 0, "input": 0, "starve": 0, "squeal": 0, "gate": -48,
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
			for _, note := range []int{5000, 1300} {
				out, step := settled(kind, float64(note), 0.25, values), note%1000
				if step == 0 {
					step = 1000
				} else {
					step = 100
				}
				top := max(at(out, float64(note)), at(out, float64(2*note)))
				worst, where := -200.0, 0
				for frequency := step; frequency < 20000; frequency += step {
					if frequency%note != 0 {
						if l := at(out, float64(frequency)); l > worst {
							worst, where = l, frequency
						}
					}
				}
				if *table {
					t.Logf("%s: at %d Hz an alias at %d Hz is %.1f dB under the note, at %.1f dB", name, note, where, top-worst, worst)
				}
				least := 60.0
				if name == "biting-fuzz" && note == 5000 {
					least = 46 // whose snarl lifts the band that it folds into by 26 dB
				}
				// the octave-fuzz leaves nothing of a note so high, nor an alias that is heard
				if top-worst < least && worst > -110 {
					t.Errorf("%s %v: at %d Hz an alias at %d Hz is %.1f dB under the note", name, values, note, where, top-worst)
				}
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
	// hump; the tone takes the highs down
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
	// heard without its canyon, which is just where they are
	if s := dirt(Find("fuzz"), 0.02, map[string]float32{"middles": 60}); s < -12 {
		t.Errorf("the sustain fuzz at a low volume still makes harmonics, but they are %.1f dB", s)
	}
	// starved of bias, it gates a quiet note
	starved := rootMeanSquare(settled(kind, 200, 0.01, map[string]float32{"bias": 0}))
	fed := rootMeanSquare(settled(kind, 200, 0.01, map[string]float32{"bias": 100}))
	if d := 20 * math.Log10(fed/starved); d < 12 {
		t.Errorf("a starved bias takes only %.1f dB off a quiet note", d)
	}
}

// pickedString is a string that rings from a pick on, as a bright pickup at the bridge hears
// it, whose harmonics are stronger than the note, or a dark one at the neck.
func pickedString(frequency, seconds float64, bright bool) []float32 {
	samples := make([]float32, int(seconds*Rate))
	for n := 1.0; n*frequency < 7000 && n < 40; n++ {
		dull := n * frequency / 1800
		level := math.Sin(math.Pi*0.28*n) / math.Pow(n, 1.3) / (1 + dull*dull)
		if bright {
			level = 3 * math.Sin(math.Pi*0.13*n) * math.Abs(math.Sin(math.Pi*0.12*n)) / n / (1 + dull*dull/2)
		}
		for i := range samples {
			t := float64(i) / Rate
			samples[i] += float32(0.15 * level * math.Exp(-t*(0.5+0.1*n)) * min(1, t/0.002) * math.Sin(2*math.Pi*n*frequency*t+n*n))
		}
	}
	return samples
}

// A chord whose strings beat against each other only dies: no note of it opens again by itself.
func TestPulseFuzzOpensForPicks(t *testing.T) {
	kind := Find("pulse-fuzz")
	for _, strings := range [][]float64{{82.4, 123.6}, {110, 164.6, 220.7}, {82.2, 110, 147.1, 196, 247.2, 330.2}, {110.3, 164.8, 220, 277.5, 329}, {98, 123.2, 146.9, 196.4, 247.5, 391}} {
		in := ringing(7, strings...)
		loud := float32(0.057 / loudHalf(in[:2*Rate]))
		for i := range in {
			in[i] *= loud
		}
		rise := func(samples []float32, at int) float64 {
			return 20 * math.Log10(rootMeanSquare(samples[at+Rate/10:at+Rate/5])/rootMeanSquare(samples[at:at+Rate/10]))
		}
		out, most, where := play(kind.New(), kind, in, nil), 0.0, 0
		for at := Rate / 2; at+Rate/5 <= len(out); at += Rate / 20 {
			if more := rise(out, at) - max(rise(in, at), 0); more > most {
				most, where = more, at
			}
		}
		if *table {
			t.Logf("%v: it rises by %.1f dB more than the guitar after %.2f s", strings, most, float64(where)/Rate)
		}
		if most > 1 {
			t.Errorf("%v: it rises by %.1f dB more than the guitar after %.2f s, without a pick", strings, most, float64(where)/Rate)
		}
	}
}

// The octave is far over the note with any pickup, and rises with its knob all the way.
func TestOctaveFuzz(t *testing.T) {
	kind := Find("octave-fuzz")
	for _, bright := range []bool{false, true} {
		for _, frequency := range []float64{110, 146, 196, 246, 330, 440, 660} {
			in, before := pickedString(frequency, 1, bright), math.Inf(-1)
			for _, octave := range []float32{0, 25, 50, 75, 100} {
				out := play(kind.New(), kind, in, with(kind, map[string]float32{"octave": octave}))[Rate/2:]
				over := at(out, 2*frequency) - at(out, frequency)
				if over < before+1 {
					t.Errorf("bright %v: at %v the octave of %v Hz is %.1f dB over the note, and before that %.1f", bright, octave, frequency, over, before)
				}
				before = over
			}
			if *table {
				t.Logf("bright %v: the octave of %v Hz is %.1f dB over the note", bright, frequency, before)
			}
			if before < 15 {
				t.Errorf("bright %v: the octave of %v Hz is only %.1f dB over the note", bright, frequency, before)
			}
		}
	}
}

// stop damps a sound within 10 ms, and adds the hiss and the hum of a pickup.
func stop(samples []float32, at int) {
	random := rand.New(rand.NewPCG(3, 4))
	for i := range samples {
		samples[i] *= min(max(1-float32(i-at)/(0.01*Rate), 0), 1)
		samples[i] += float32(0.00018*random.NormFloat64() + 0.0008*math.Sin(2*math.Pi*60*float64(i)/Rate))
	}
}

// At rest the hiss and the hum of a guitar stay far under its playing, however large the gain.
func TestDrivesRest(t *testing.T) {
	random := rand.New(rand.NewPCG(5, 6))
	in := pickedString(110, 4, true)
	loud := float32(0.057 / loudHalf(in[:Rate]))
	for i := range in {
		in[i] *= loud * min(max(1-float32(i-Rate)/(0.01*Rate), 0), 1)
		in[i] += float32(0.0002*random.NormFloat64() + 0.0002*math.Sin(2*math.Pi*60*float64(i)/Rate))
	}
	for _, name := range drives {
		kind := Find(name)
		out := play(kind.New(), kind, in, nil)
		under := 20 * math.Log10(loudHalf(out[:Rate])/rootMeanSquare(out[3*Rate:]))
		if *table {
			t.Logf("%s rests %.1f dB under the playing", name, under)
		}
		if under < 25 {
			t.Errorf("%s rests only %.1f dB under the playing", name, under)
		}
	}
}

// The crusher falls silent with the strings, whatever the pickup hums.
func TestCrusherIsSilent(t *testing.T) {
	kind, in := Find("crusher"), pickedString(110, 2, true)
	stop(in, Rate)
	out := play(kind.New(), kind, in, nil)
	note := rootMeanSquare(out[Rate/2 : Rate])
	for from := Rate + Rate/20; from+Rate/50 <= len(out); from += Rate / 50 {
		if under := 20 * math.Log10(note/rootMeanSquare(out[from:from+Rate/50])); under < 35 {
			t.Errorf("%.2f s after the string it is only %.1f dB under the note", float64(from-Rate)/Rate, under)
		}
	}
}

// No drive swallows a pick, neither after a pause nor in a riff: after 20 ms, a note is hardly
// quieter than the guitar, nor much quieter than it is later, but for those that sag on purpose.
func TestPicksAreHeard(t *testing.T) {
	one := pickedString(110, 1, true)
	in := append(append(make([]float32, Rate/2), one...), one...)
	loud := float32(0.057 / loudHalf(one)) // as a real one
	for i := range in {
		in[i] *= loud
	}
	level := func(samples []float32, start int, from, to float64) float64 {
		return 20 * math.Log10(rootMeanSquare(samples[start+int(from*Rate):start+int(to*Rate)]))
	}
	for _, name := range drives {
		kind := Find(name)
		out := play(kind.New(), kind, in, nil)
		for _, start := range []int{Rate / 2, 3 * Rate / 2} {
			under := level(in, start, 0.02, 0.15) - level(out, start, 0.02, 0.15)
			rise := level(out, start, 0.2, 0.4) - level(out, start, 0.02, 0.15)
			if *table {
				t.Logf("%s: %.1f dB under the guitar, and rises by %.1f", name, under, rise)
			}
			most := 3.5
			if name == "recorder-drive" || name == "tube" {
				most = 5
			}
			if under > most || rise > 5.5 {
				t.Errorf("%s: the pick is %.1f dB under the guitar, and the note rises by %.1f after it", name, under, rise)
			}
		}
	}
}

// A soft guitar, 9 dB under a usual one, is changed just as clearly.
func TestDrivesAreHeardSoftly(t *testing.T) {
	in := append(pickedString(110, 1, true), pickedString(247, 1, false)...)
	soft := float32(0.057 / loudHalf(in) * math.Pow(10, -9.0/20))
	for i := range in {
		in[i] *= soft
	}
	for _, name := range drives {
		kind := Find(name)
		d := alike(listen(play(kind.New(), kind, in, nil)), listen(in))
		if *table {
			t.Logf("%s: %.1f dB", name, d)
		}
		least := 2.8
		if name == "boost" {
			least = 2.2 // it only lifts what is there
		}
		if d < least {
			t.Errorf("%s: only %.1f dB from the guitar", name, d)
		}
	}
}

// Every note runs down through the folds, however loud the guitar is.
func TestFolder(t *testing.T) {
	kind := Find("folder")
	for _, decibels := range []float64{-9, 0, 9} {
		in := pickedString(110, 2.5, true)
		for i := range in {
			in[i] *= float32(math.Pow(10, decibels/20))
		}
		if d := alike(listen(play(kind.New(), kind, in, nil)), listen(in)); d < 6 {
			t.Errorf("at %v dB it is only %.1f dB from the guitar", decibels, d)
		}
		out, before := play(kind.New(), kind, in, nil), math.Inf(1)
		for _, from := range []float64{0.1, 0.6, 1.2, 2} {
			// how often the wave turns round in each period
			var turns float64
			const periods = 10
			part := out[int(from*Rate) : int(from*Rate)+periods*Rate/110]
			for i := 1; i+1 < len(part); i++ {
				if part[i] > part[i-1] && part[i] >= part[i+1] {
					turns += 1.0 / periods
				}
			}
			if *table {
				t.Logf("at %v dB, after %v s, %.1f turns", decibels, from, turns)
			}
			if turns > before-0.7 {
				t.Errorf("at %v dB, after %v s, the wave turns %.1f times in a period, and before that %.1f times", decibels, from, turns, before)
			}
			before = turns
		}
	}
}

// The paper flaps with the lowest string, also under a chord.
func TestTornSpeaker(t *testing.T) {
	kind := Find("torn-speaker")
	flap := func(tear float32) float64 {
		in := ringing(1, 82, 123, 165, 206, 247, 330)
		out := play(kind.New(), kind, in, with(kind, map[string]float32{"tear": tear}))[Rate/2:]
		high := pole(1200, 1)
		var sum float64
		for range 3 {
			high.Reset()
			high.HighPass(out)
		}
		for i, v := range out {
			out[i] = max(v, -v)
			sum += float64(out[i])
		}
		return math.Pow(10, at(out, 82)/20) / (sum / float64(len(out)))
	}
	if whole, torn := flap(0), flap(76); torn < 0.4 || torn < 2*whole {
		t.Errorf("what is above 1.2 kHz swings by %.2f with the string, and without the tear by %.2f", torn, whole)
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
	// a pick is hardly louder than the note after it, and between them the tube gasps
	for _, strings := range [][]float64{{110}, {82, 123, 165, 206, 247, 330}} {
		in := ringing(1, strings...)
		scale := float32(0.057 / loudHalf(in))
		for i := range in {
			in[i] *= scale
		}
		out = play(kind.New(), kind, in, nil)
		level := func(from, to float64) float64 {
			return 20 * math.Log10(rootMeanSquare(out[int(from*Rate):int(to*Rate)]))
		}
		pick, gasp, swell := level(0, 0.02), level(0.04, 0.12), level(0.35, 0.55)
		if *table {
			t.Logf("%d strings: %.1f dB, %.1f and %.1f", len(strings), pick, gasp, swell)
		}
		if pick > swell+3 || swell-gasp < 4 || swell-gasp > 9 {
			t.Errorf("%d strings: a pick at %.1f dB sinks to %.1f, and swells to %.1f", len(strings), pick, gasp, swell)
		}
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

// Turning any knob from one end to the other makes no step larger than the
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
