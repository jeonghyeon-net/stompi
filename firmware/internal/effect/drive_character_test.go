package effect

import (
	"math"
	"testing"
)

func init() {
	drives = append(drives, "british-crunch", "warm-drive", "reed-fuzz", "biting-fuzz", "doom-fuzz", "plasma",
		"recorder-drive", "torn-speaker", "feedback-drive")
	// the notes of the test are half a second long, which is too short for a slow bloom
	for _, knob := range []string{"feedback", "bloom", "harmonic"} {
		setup("feedback-drive", knob, map[string]float32{"feedback": 100, "bloom": 50})
	}
}

// ringing plays strings that fade at different speeds, each with its overtones.
func ringing(seconds float64, frequencies ...float64) []float32 {
	out := make([]float32, int(seconds*Rate))
	for s, frequency := range frequencies {
		for n := 1.0; n <= 8; n++ {
			for i, v := range sine(n*frequency, 0.05/n, len(out)) {
				out[i] += v * float32(math.Exp(-float64(i)/Rate*(0.3+0.15*float64((3*s)%5))*(1+n/8)))
			}
		}
	}
	return out
}

// A held note blooms into its octave, and dies with the string.
func TestFeedbackDrive(t *testing.T) {
	kind := Find("feedback-drive")
	in := append(ringing(2, 220), make([]float32, Rate)...)
	level := func(feedback float32, from int) float64 {
		out := play(kind.New(), kind, in, with(kind, map[string]float32{"feedback": feedback, "bloom": 300}))
		rest := 20 * math.Log10(peak(out[2*Rate+Rate/8:]))
		if *table {
			t.Logf("an eighth of a second after the string: %.1f dB", rest)
		}
		if rest > -53 {
			t.Errorf("an eighth of a second after the string it is still at %.1f dB", rest)
		}
		part := out[from : from+Rate/10]
		return at(part, 440) - at(part, 220)
	}
	if early, late := level(100, Rate/50)-level(0, Rate/50), level(100, Rate)-level(0, Rate); early > 1 || late < 6 {
		t.Errorf("the feedback lifts the octave by %.1f dB at first, and then by %.1f", early, late)
	}
}

// In a chord it sings what a string has, without a jump.
func TestFeedbackIsInTune(t *testing.T) {
	kind := Find("feedback-drive")
	frequencies := []float64{82.2, 110, 147.1, 196, 247.2, 330.2}
	in := ringing(6, frequencies...)
	for harmonic := range kind.Parameters[kind.index("harmonic")].Choices {
		block := kind.New().(*feedbackDrive)
		var before float64
		for at := 0; at < len(in); at += Rate / 20 {
			out := play(block, kind, in[at:at+Rate/20], with(kind, map[string]float32{"harmonic": float32(harmonic)}))
			level := 20 * math.Log10(rootMeanSquare(out))
			if step := level - before; at > Rate/2 && math.Abs(step) > 3 {
				t.Errorf("%d: a step of %.1f dB after %.2f s", harmonic, step, float64(at)/Rate)
			}
			before = level
			off := math.Inf(1)
			for _, frequency := range frequencies {
				for n := 1.0; n <= 8; n++ {
					off = min(off, math.Abs(1200*math.Log2(float64(block.note)/(n*frequency))))
				}
			}
			if at > Rate/4 && off > 10 {
				t.Errorf("%d: after %.2f s it sings %.1f Hz, %.0f cents from any string", harmonic, float64(at)/Rate, block.note, off)
			}
		}
	}
}

// The arc makes nothing out of what is too quiet to strike it.
func TestPlasma(t *testing.T) {
	kind := Find("plasma")
	loud, quiet := rootMeanSquare(settled(kind, 200, 0.03, map[string]float32{"crackle": 0})), rootMeanSquare(settled(kind, 200, 0.001, map[string]float32{"crackle": 0}))
	if d := 20 * math.Log10(loud/quiet); d < 60 {
		t.Errorf("a note 30 dB quieter comes out only %.1f dB quieter", d)
	}
}

// The first fuzz clips one side of the wave apart from the other, and so has even harmonics.
func TestReedFuzz(t *testing.T) {
	second, third := harmonics(settled(Find("reed-fuzz"), 200, 0.08, nil), 200)
	if second < -20 || third < -20 {
		t.Errorf("the 2nd and 3rd harmonics are %.1f and %.1f dB", second, third)
	}
}

// The octave rises with its knob, also from a string whose second harmonic is strong.
func TestDoomFuzz(t *testing.T) {
	kind := Find("doom-fuzz")
	in := sine(200, 0.05, Rate)
	for i, v := range sine(400, 0.04, Rate) {
		in[i] += v
	}
	octave := func(amount float32) float64 {
		out := play(kind.New(), kind, in, with(kind, map[string]float32{"octave": amount}))[Rate/2:]
		return at(out, 400) - at(out, 200)
	}
	if low, high := octave(0), octave(100); high-low < 6 {
		t.Errorf("the octave is at %.1f dB without the knob, and %.1f with it", low, high)
	}
}

// A loud note stays clear at the defaults, whatever crackles as it dies.
func TestPlasmaIsClear(t *testing.T) {
	out := settled(Find("plasma"), 200, 0.1, nil)
	var all, note float64
	for _, v := range out {
		all += float64(v * v)
	}
	for n := 1.0; n*200 < Rate/2; n++ {
		note += math.Pow(10, at(out, 200*n)/10) / 2
	}
	if rest := all/float64(len(out)) - note; 10*math.Log10(note/max(rest, 1e-12)) < 25 {
		t.Errorf("what is not of the note is only %.1f dB under it", 10*math.Log10(note/rest))
	}
}

// Harder playing is never quieter, however much the squash holds it down.
func TestWarmDrive(t *testing.T) {
	kind := Find("warm-drive")
	for _, squash := range []float32{0, 55, 100} {
		most := math.Inf(-1)
		for decibels := -50.0; decibels <= -8; decibels += 6 {
			out := settled(kind, 196, math.Pow(10, decibels/20), map[string]float32{"squash": squash})
			level := 20 * math.Log10(rootMeanSquare(out))
			if most = max(most, level); level < most-1.5 {
				t.Errorf("with a squash of %v a note at %v dB comes out %.1f dB below a softer one", squash, decibels, most-level)
			}
		}
	}
}

// Notes up the neck are as loud as the low ones, though their octave falls into the notch.
func TestDoomFuzzUpTheNeck(t *testing.T) {
	kind := Find("doom-fuzz")
	for decibels, limit := range map[float64]float64{-26: 4, -42: 6} {
		var low float64
		for _, frequency := range []float64{110, 166, 246, 330, 494, 660} {
			level := 20 * math.Log10(rootMeanSquare(settled(kind, frequency, math.Pow(10, decibels/20), nil)))
			if frequency == 110 {
				low = level
			}
			if math.Abs(level-low) > limit {
				t.Errorf("at %v dB a note of %v Hz is %.1f dB louder than one of 110", decibels, frequency, level-low)
			}
		}
	}
}

// The automatic level ducks under a pick, and then lets a note rise that fades by itself.
func TestRecorderDrive(t *testing.T) {
	kind, in := Find("recorder-drive"), strum(1.5, 196)
	for i := range in {
		in[i] *= 0.2
	}
	out := play(kind.New(), kind, in, nil)
	// against the guitar
	level := func(from, to float64) float64 {
		part := func(samples []float32) float64 { return rootMeanSquare(samples[int(from*Rate):int(to*Rate)]) }
		return 20 * math.Log10(part(out)/part(in))
	}
	if ducked, later := level(0.02, 0.1), level(0.8, 1); later-ducked < 12 {
		t.Errorf("against the guitar, a pick ducks to %.1f dB and comes up to %.1f", ducked, later)
	}
}
