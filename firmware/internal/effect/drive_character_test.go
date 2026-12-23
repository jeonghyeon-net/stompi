package effect

import (
	"math"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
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

// The string that was played stays under its octave, about as loud.
func TestDoomFuzzKeepsTheString(t *testing.T) {
	kind := Find("doom-fuzz")
	for _, strings := range [][]float64{{82}, {110}, {82, 123, 164}, {82, 123, 165, 206, 247, 330}, {110, 165, 220, 277, 330}} {
		in := ringing(2, strings...)
		loud := float32(0.057 / loudHalf(in))
		for i := range in {
			in[i] *= loud
		}
		out := play(kind.New(), kind, in, nil)[Rate/2 : 3*Rate/2]
		note, octave, all := at(out, strings[0]), at(out, 2*strings[0]), 20*math.Log10(rootMeanSquare(out)*math.Sqrt2)
		if *table {
			t.Logf("%v: the string is at %.1f dB, its octave at %.1f and all at %.1f", strings, note, octave, all)
		}
		if note < all-12 || note < octave-8 {
			t.Errorf("%v: the string is at %.1f dB, its octave at %.1f and all at %.1f", strings, note, octave, all)
		}
	}
}

// Every dB of the booster is one, from the guitar as it is, and it warms the sound.
func TestBoost(t *testing.T) {
	kind, in := Find("boost"), append(pickedString(110, 1, true), pickedString(196, 1, true)...)
	level := float32(0.057 / loudHalf(in))
	for i := range in {
		in[i] *= level
	}
	for voicing, name := range kind.Parameters[kind.index("voicing")].Choices {
		var levels []float64
		for _, gain := range []float32{0, 3, 6} {
			out := play(kind.New(), kind, in, with(kind, map[string]float32{"voicing": float32(voicing), "gain": gain}))
			levels = append(levels, 20*math.Log10(loudHalf(out)/loudHalf(in)))
		}
		if *table {
			t.Logf("%s at 0, 3 and 6 dB: %.1f", name, levels)
		}
		if math.Abs(levels[0]) > 2.5 || voicing == 0 && math.Abs(levels[0]) > 0.5 {
			t.Errorf("%s at 0 dB is %.1f dB louder than the guitar", name, levels[0])
		}
		if more := levels[2] - levels[0]; more < 5 || more > 6.7 {
			t.Errorf("%s: 6 dB make it %.1f dB louder", name, more)
		}
	}
	if second, _ := harmonics(settled(kind, 200, 0.12, map[string]float32{"voicing": 0}), 200); second < -26 {
		t.Errorf("flat, the second harmonic of a note is only %.1f dB", second)
	}
}

// The gate lets every string ring for as long, however loud it is, and then shuts once.
func TestGatedShutsOnce(t *testing.T) {
	kind := Find("gated")
	for _, decibels := range []float64{-9, 0, 6} {
		for _, frequency := range []float64{82, 110, 147, 196, 330} {
			in := pickedString(frequency, 5, true)
			loud := float32(0.057 / loudHalf(in[:Rate]) * math.Pow(10, decibels/20))
			for i := range in {
				in[i] *= loud
			}
			out := play(kind.New(), kind, in, nil)
			first, last := 0, 0
			for from := Rate / 10; from+Rate/50 <= len(out); from += Rate / 50 {
				if level := rootMeanSquare(out[from:from+Rate/50]) / rootMeanSquare(out[Rate/20:Rate/5]); level > 0.1 {
					last = from
				} else if first == 0 {
					first = from
				}
			}
			if *table {
				t.Logf("%.0f Hz at %v dB is torn from %.2f s and shut from %.2f", frequency, decibels, float64(first)/Rate, float64(last)/Rate)
			}
			if first < Rate || last > first+Rate/2 || last > 4*Rate {
				t.Errorf("%.0f Hz at %v dB is torn from %.2f s and shut from %.2f", frequency, decibels, float64(first)/Rate, float64(last)/Rate)
			}
		}
	}
}

// A pick opens the gate wherever it stands, also with a soft guitar.
func TestGatedLetsPicksThrough(t *testing.T) {
	kind, in := Find("gated"), pickedString(110, 1, true)
	soft := float32(0.057 / loudHalf(in) * math.Pow(10, -9.0/20))
	for i := range in {
		in[i] *= soft
	}
	for _, gate := range []float32{-40, -34, -24, -14} {
		out := play(kind.New(), kind, in, with(kind, map[string]float32{"gate": gate}))
		if level := 20 * math.Log10(rootMeanSquare(out[Rate/100:Rate/10])/rootMeanSquare(in[Rate/100:Rate/10])); level < 0 {
			t.Errorf("with the gate at %v dB a soft pick is %.1f dB quieter than the guitar", gate, -level)
		}
	}
}

// A soft chord is not chopped by the bias.
func TestBitingFuzzHoldsSoftNotes(t *testing.T) {
	kind := Find("biting-fuzz")
	for _, strings := range [][]float64{{82}, {110}, {82, 123, 165, 206, 247, 330}} {
		in := ringing(3, strings...)
		soft := float32(0.057 / loudHalf(in) * math.Pow(10, -9.0/20))
		for i := range in {
			in[i] *= soft
		}
		out := play(kind.New(), kind, in, nil)
		before := math.Inf(-1)
		for from := Rate / 10; from+Rate/20 <= len(out); from += Rate / 20 {
			level := 20 * math.Log10(rootMeanSquare(out[from:from+Rate/20]))
			if level < before-4 {
				t.Errorf("%v: after %.2f s it falls by %.1f dB at once", strings, float64(from)/Rate, before-level)
			}
			before = level
		}
	}
}

// At its end the automatic level still lets the strum be heard.
func TestAutomaticLevelKeepsTheStrum(t *testing.T) {
	kind, in := Find("recorder-drive"), ringing(2, 82, 123, 165, 206, 247, 330)
	loud := float32(0.057 / loudHalf(in))
	for i := range in {
		in[i] *= loud
	}
	level := func(samples []float32, from, to float64) float64 {
		return 20 * math.Log10(rootMeanSquare(samples[int(from*Rate):int(to*Rate)]))
	}
	falls := func(automatic float32) (float64, float64) {
		out := play(kind.New(), kind, in, with(kind, map[string]float32{"automatic": automatic}))
		return level(in, 0.05, 0.25) - level(out, 0.05, 0.25), level(out, 0.05, 0.25) - level(out, 1.8, 2)
	}
	_, still := falls(0)
	under, risen := falls(100)
	if *table {
		t.Logf("the strum is %.1f dB under the guitar, and falls by %.1f dB, without it by %.1f", under, risen, still)
	}
	if under > 12.5 || still-risen < 6 {
		t.Errorf("the strum is %.1f dB under the guitar, and falls by %.1f dB, without it by %.1f", under, risen, still)
	}
}

// No knob drives the output into full scale, with a guitar as loud as a real one or 3 dB hotter:
// neither one of them at either of its ends, nor all of the tone together.
func TestDrivesStayBelowFullScale(t *testing.T) {
	in := make([]float32, 0, 4*Rate)
	for _, strings := range [][]float64{{82, 123, 165, 206, 247, 330}, {82}, {110, 165, 220, 277, 330}, {330}} {
		chord := make([]float32, Rate)
		for _, frequency := range strings {
			for i, v := range pickedString(frequency, 1, len(in) >= 2*Rate) {
				chord[i] += v
			}
		}
		loud := float32(0.07 / loudHalf(chord))
		for _, v := range chord {
			in = append(in, loud*v)
		}
	}
	tones := map[string]bool{"bass": true, "body": true, "low": true, "middle": true, "middles": true, "treble": true, "high": true, "presence": true, "tone": true}
	for _, name := range drives {
		kind := Find(name)
		up := map[string]float32{}
		tries := []map[string]float32{up}
		for _, parameter := range kind.Parameters {
			if parameter.Name == "level" {
				continue // which is there to go beyond
			}
			tries = append(tries, map[string]float32{parameter.Name: parameter.Min}, map[string]float32{parameter.Name: parameter.Max})
			if tones[parameter.Name] {
				up[parameter.Name] = parameter.Max
			}
		}
		for _, values := range tries {
			if most := 20 * math.Log10(peak(play(kind.New(), kind, in, with(kind, values)))); most > -1 {
				t.Errorf("%s with %v reaches %.1f dB", name, values, most)
			} else if *table && most > -4 {
				t.Logf("%s with %v reaches %.1f dB", name, values, most)
			}
		}
	}
}

// The switches of the growl change its sound and not how loud it is.
func TestGrowlIsEven(t *testing.T) {
	kind, in := Find("growl"), make([]float32, 2*Rate)
	for _, frequency := range []float64{82, 123, 165, 206, 247, 330} {
		for i, v := range pickedString(frequency, 2, true) {
			in[i] += v
		}
	}
	loud := float32(0.057 / loudHalf(in))
	for i := range in {
		in[i] *= loud
	}
	level := func(values map[string]float32) float64 {
		return 20 * math.Log10(loudHalf(play(kind.New(), kind, in, with(kind, values)))/loudHalf(in))
	}
	least, most := math.Inf(1), math.Inf(-1)
	for grunt := range 3 {
		for attack := range 3 {
			now := level(map[string]float32{"grunt": float32(grunt), "attack": float32(attack)})
			if *table {
				t.Logf("grunt %v and attack %v: %.1f dB", grunt, attack, now)
			}
			least, most = min(least, now), max(most, now)
		}
	}
	bass := level(map[string]float32{"bass": 100}) - level(nil)
	if *table {
		t.Logf("from %.1f to %.1f dB, and the bass lifts it by %.1f", least, most, bass)
	}
	if least < -2 || most > least+6 || bass > 6 {
		t.Errorf("from %.1f to %.1f dB, and the bass lifts it by %.1f", least, most, bass)
	}
}

// A chord is pinched as clearly as a note: its edges grow against the rest after the pick.
func TestPulseFuzzPinchesChords(t *testing.T) {
	kind := Find("pulse-fuzz")
	for _, strings := range [][]float64{{110}, {110, 165}, {82, 123, 165, 206, 247, 330}} {
		in := make([]float32, Rate)
		for _, frequency := range strings {
			for i, v := range pickedString(frequency, 1, true) {
				in[i] += v
			}
		}
		loud := float32(0.057 / loudHalf(in))
		for i := range in {
			in[i] *= loud
		}
		edges := func(pinch float32, from float64) float64 {
			out := play(kind.New(), kind, in, with(kind, map[string]float32{"pinch": pinch}))
			part := out[int(from*Rate):int((from+0.1)*Rate)]
			high := append([]float32(nil), part...)
			var above, further, below section
			above.aim(signal.HighPass, 1000, 0.7071, 0)
			further.aim(signal.HighPass, 1000, 0.7071, 0)
			below.aim(signal.LowPass, 4000, 0.7071, 0)
			filtered(high, &above, &further, &below)
			return 20 * math.Log10(rootMeanSquare(high)/rootMeanSquare(part))
		}
		grown := edges(70, 0.6) - edges(0, 0.6) - edges(70, 0.01) + edges(0, 0.01)
		if *table {
			t.Logf("%v: the pinch lifts the edges by %.1f dB", strings, grown)
		}
		if grown < 3 {
			t.Errorf("%v: the pinch lifts the edges by only %.1f dB", strings, grown)
		}
	}
}
