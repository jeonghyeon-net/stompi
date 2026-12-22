package effect

import (
	"math"
	"testing"
)

func init() {
	drives = append(drives, "british-crunch", "american-crunch", "warm-drive", "reed-fuzz", "biting-fuzz", "doom-fuzz", "plasma",
		"recorder-drive", "console-fuzz", "velvet", "torn-speaker", "feedback-drive")
}

// A held note blooms into its octave, and dies with the string.
func TestFeedbackDrive(t *testing.T) {
	kind := Find("feedback-drive")
	in := append(sine(220, 0.1, 2*Rate), make([]float32, Rate)...)
	out := play(kind.New(), kind, in, with(kind, map[string]float32{"feedback": 100, "bloom": 300}))
	early, late := out[Rate/50:Rate/50+Rate/10], out[Rate:Rate+Rate/10]
	if before, after := at(early, 440)-at(early, 220), at(late, 440)-at(late, 220); before > -6 || after < 10 {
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
