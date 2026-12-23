package effect

import (
	"math"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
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
			if note/under < 20 {
				continue // nobody hears that, only its harmonics
			}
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
	if louder := 20 * math.Log10(rootMeanSquare(out)/rootMeanSquare(in)); louder < 0 || louder > 6.5 {
		t.Errorf("it is %.1f dB louder than the guitar", louder)
	}
}

// What a guitar speaker plays, from 75 Hz up, is as loud as the guitar: the squares under it
// are heard by their harmonics.
func TestOctaveDownFuzzThroughASpeaker(t *testing.T) {
	kind, in := Find("sub-fuzz"), guitar(4, 82.4, 110, 146.8, 196, 246.9, 329.6)
	speaker := func(samples []float32) float64 {
		var cut [2]section
		for at := 0; at+span <= len(samples); at += span {
			cut[0].aim(signal.HighPass, 75, 0.541, 0)
			cut[1].aim(signal.HighPass, 75, 1.307, 0)
			filtered(samples[at:at+span], &cut[0], &cut[1])
		}
		return 20 * math.Log10(loudHalf(samples))
	}
	if louder := speaker(play(kind.New(), kind, in, nil)) - speaker(in); louder < 0 {
		t.Errorf("through a speaker it is %.1f dB quieter than the guitar", -louder)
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

// The octave-down fuzz stays with the chord as it dies, even when something knocks
// on the guitar, and is still as soon as a string is damped.
func TestOctaveDownFuzzEndsWell(t *testing.T) {
	kind := Find("sub-fuzz")
	chord := guitar(4, 110, 138.6, 164.8)
	for i := range 48 {
		chord[2*Rate+i] += 0.02 * float32(1-2*(i/4%2))
	}
	out := play(kind.New(), kind, chord, nil)
	if low, all := at(out[3*Rate:], 55), 20*math.Log10(rootMeanSquare(out[3*Rate:])); low > all-15 {
		t.Errorf("a dying chord gets an octave of %.1f dB below its %.1f dB", low, all)
	}
	damped := append(guitar(1, 41.2), make([]float32, Rate)...)
	out = play(kind.New(), kind, damped, nil)
	if before, after := rootMeanSquare(out[Rate/2:Rate]), rootMeanSquare(out[Rate+Rate/10:Rate+Rate/5]); after > before/50 {
		t.Errorf("a tenth of a second after the string it is only %.1f dB lower", 20*math.Log10(before/after))
	}
}

// Where a bass amp has to be clean it is, as it comes.
func TestClearBassIsClean(t *testing.T) {
	for _, frequency := range []float64{41.2, 110, 440} {
		out := settled(Find("clear-bass"), frequency, 0.2, nil)
		if d := at(out, 2*frequency) - at(out, frequency); d > -34 {
			t.Errorf("%.0f Hz: the second harmonic is %.1f dB under the note", frequency, -d)
		}
	}
}

// The compressors of a bass amp lift what is played, and not the noise after it.
func TestBassCompressorsLeaveNoise(t *testing.T) {
	kind := Find("slap")
	noise := sine(100, 0.0002, Rate)
	pressed, open := play(kind.New(), kind, noise, with(kind, map[string]float32{"low-compression": 100})), play(kind.New(), kind, noise, with(kind, map[string]float32{"low-compression": 0}))
	if d := 20 * math.Log10(rootMeanSquare(pressed[Rate/2:])/rootMeanSquare(open[Rate/2:])); d > 3 {
		t.Errorf("noise comes out %.1f dB louder", d)
	}
}
