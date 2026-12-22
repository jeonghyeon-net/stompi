package effect

import (
	"math"
	"testing"
)

func init() {
	for name, knobs := range map[string][]string{"flip-top": {"gain"}, "clear-bass": {"growl"}, "slap": {"gain"},
		"studio-channel": {"gain", "iron"}, "parallel-bass": {"distortion", "gain"}} {
		gains[name] = knobs
	}
	drives = append(drives, "growl", "bass-driver", "pulse-fuzz")
	setup("clear-bass", "frequency", map[string]float32{"middle": 100})
}

// The octave-down fuzz plays one octave under a note, or two, from the lowest string
// of a bass up, and is about as loud as the guitar.
func TestOctaveDownFuzz(t *testing.T) {
	for _, note := range []float64{41.2, 55, 98, 196, 392} {
		for name, under := range map[string]float64{"down": 2, "down2": 4} {
			values := map[string]float32{"down": 0, "down2": 0, "tone": 100}
			values[name] = 100
			out := settled(Find("sub-fuzz"), note, 0.1, values)
			if low, dry := at(out, note/under), at(out, note); low < dry-6 {
				t.Errorf("%s of %.0f Hz: %.1f dB against %.1f dB of the note", name, note, low, dry)
			}
		}
	}
	in := guitar(4, 82.4, 110, 146.8, 196, 246.9, 329.6)
	kind := Find("sub-fuzz")
	out := play(kind.New(), kind, in, nil)
	if louder := 20 * math.Log10(rootMeanSquare(out)/rootMeanSquare(in)); math.Abs(louder) > 3 {
		t.Errorf("it is %.1f dB louder than the guitar", louder)
	}
}

// The lows of a bass come through its drives: at 60 Hz they lose less than at the
// overdrive for a guitar.
func TestBassDrivesKeepTheLows(t *testing.T) {
	for _, name := range []string{"growl", "bass-driver", "pulse-fuzz"} {
		out := settled(Find(name), 60, 0.1, nil)
		if lost := at(sine(60, 0.1, Rate/2), 60) - at(out, 60); lost > 4 {
			t.Errorf("%s takes %.1f dB at 60 Hz", name, lost)
		}
	}
}
