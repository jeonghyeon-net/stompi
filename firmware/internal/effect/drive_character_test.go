package effect

import (
	"math"
	"testing"
)

func init() {
	drives = append(drives, "british-crunch", "warm-drive", "reed-fuzz", "biting-fuzz", "doom-fuzz", "plasma",
		"recorder-drive", "console-fuzz", "torn-speaker", "feedback-drive")
	// the notes of the test are half a second long, which is too short for a slow bloom
	for _, knob := range []string{"feedback", "bloom", "harmonic"} {
		setup("feedback-drive", knob, map[string]float32{"feedback": 100, "bloom": 200})
	}
}

// A held note blooms into its octave, and dies with the string.
func TestFeedbackDrive(t *testing.T) {
	kind := Find("feedback-drive")
	in := append(sine(220, 0.1, 2*Rate), make([]float32, Rate)...)
	out := play(kind.New(), kind, in, with(kind, map[string]float32{"feedback": 100, "bloom": 300}))
	early, late := out[Rate/50:Rate/50+Rate/10], out[Rate:Rate+Rate/10]
	if before, after := at(early, 440)-at(early, 220), at(late, 440)-at(late, 220); before > -6 || after < 3 {
		t.Errorf("the octave is at %.1f dB from the note at first, and then at %.1f", before, after)
	}
	if rest := peak(out[2*Rate+3*Rate/4:]); rest > 1e-3 {
		t.Errorf("it sings on at %.4f without a string", rest)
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

// The song stays on its note while a chord fades unevenly, and stops with the strings.
func TestFeedbackStays(t *testing.T) {
	kind := Find("feedback-drive")
	chord := make([]float32, 4*Rate)
	for i, frequency := range []float64{146.8, 220, 293.7, 370} {
		for j, v := range sine(frequency, 0.05, len(chord)) {
			chord[j] += v * float32(math.Exp(-float64(j)/Rate*float64(4-i)/3))
		}
	}
	block := kind.New().(*feedbackDrive)
	play(block, kind, chord[:Rate/2], nil)
	first := block.note
	play(block, kind, chord[Rate/2:2*Rate], nil)
	if last := block.note; first == 0 || math.Abs(float64(last/first)-1) > 0.03 {
		t.Errorf("it sings to %.1f Hz, and later to %.1f", first, last)
	}
	out := play(kind.New(), kind, append(sine(220, 0.1, 2*Rate), make([]float32, Rate)...), nil)
	if rest := 20 * math.Log10(peak(out[2*Rate+Rate/8:])); rest > -55 {
		t.Errorf("an eighth of a second after the string it is still at %.1f dB", rest)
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
