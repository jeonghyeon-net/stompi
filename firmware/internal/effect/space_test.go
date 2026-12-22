package effect

import (
	"math"
	"testing"
)

func init() {
	setup("tape-loop", "wear", map[string]float32{"time": 0.7, "feedback": 90})
	setup("tape-loop", "feedback", map[string]float32{"time": 0.7})
}

// The first echo of the oil can is as far off as the wipers are, and the others
// follow it a turn apart.
func TestOilCanTurns(t *testing.T) {
	in := make([]float32, Rate)
	in[0] = 1
	out := playWith(Find("oil-can"), newOilCan(), in, 120, map[string]float32{
		"time": 300, "distance": 50, "wobble": 0, "oil": 0, "tone": 6000, "feedback": 100, "mix": 100})
	for i, want := range []int{150, 450, 750} {
		from := (want - 50) * Rate / 1000
		if at := loudestFrame(out[:from+Rate/10], from); math.Abs(float64(at*1000/Rate-want)) > 3 {
			t.Errorf("echo %d comes after %d ms, not %d", i+1, at*1000/Rate, want)
		}
	}
}

// The bands of the prism come back in the order that its knob says.
func TestPrismOrder(t *testing.T) {
	for order, lowFirst := range []bool{true, false} {
		out := playWith(Find("prism-delay"), Find("prism-delay").New(), click(1), 120, map[string]float32{
			"time": 700, "order": float32(order), "spread": 100, "feedback": 0, "mix": 100})
		low, high := middle(around(out, 110, 3)), middle(around(out, 3600, 3))
		if (low+0.3 < high) != lowFirst || math.Abs(low-high) < 0.3 {
			t.Errorf("order %d: the lows come after %.2f s, the highs after %.2f", order, low, high)
		}
	}
}

// However long a note is, only its start is thrown into the dub echo.
func TestDubThrows(t *testing.T) {
	in := append(sine(500, 0.3, Rate), make([]float32, Rate)...)
	out := playWith(Find("dub-echo"), newDubEcho(), in, 120, map[string]float32{"time": 1200, "throw": 100, "splash": 0, "feedback": 0, "mix": 100})
	if early, late := energy(out, 1.2, 1.35), energy(out, 1.6, 1.9); early < 100*late {
		t.Errorf("%.2g of the start comes back and %.2g of the rest", early, late)
	}
}

// A chord that rings on is one stroke, however its strings beat, and its echo is in time.
func TestDubHearsStrokes(t *testing.T) {
	surprise, count := newSurprise(), 0
	in := strum(6, 82.4, 123.5, 164.8, 207.7, 246.9, 329.6)
	for at := 0; at+Frames <= len(in); at += Frames {
		if surprise.next(in[at : at+Frames]) {
			count++
		}
	}
	if count != 1 {
		t.Errorf("one stroke is heard as %d", count)
	}
	out := playWith(Find("dub-echo"), newDubEcho(), click(3), 120, map[string]float32{"time": 500, "splash": 0, "feedback": 90, "mix": 100})
	for i := 1; i <= 3; i++ {
		from := i*Rate/2 - Rate/20
		if at := loudestFrame(out[:from+Rate/10], from); max(at-i*Rate/2, i*Rate/2-at) > Rate/200 {
			t.Errorf("echo %d comes after %d ms", i, at*1000/Rate)
		}
	}
}

// Each stroke is heard over the strings that still ring, a soft one too.
func TestDubHearsSoftStrokes(t *testing.T) {
	chord := strum(1.5, 82.4, 123.5, 164.8, 207.7, 246.9, 329.6)
	in := make([]float32, 5*Rate)
	for i := range 16 {
		gain := float32(1)
		if i%2 == 1 {
			gain = 0.5
		}
		for j, v := range in[i*Rate/4:][:min(len(chord), len(in)-i*Rate/4)] {
			in[i*Rate/4+j] = v + gain*chord[j]*(1-float32(j)/float32(len(chord)))
		}
	}
	surprise := newSurprise()
	heard := map[int]bool{}
	for at := 0; at+Frames <= 4*Rate; at += Frames {
		if surprise.next(in[at : at+Frames]) {
			if late := at % (Rate / 4); late > Rate/10 {
				t.Errorf("something is heard %d ms after a stroke", late*1000/Rate)
			}
			heard[at/(Rate/4)] = true
		}
	}
	if len(heard) < 15 {
		t.Errorf("%d of 16 strokes are heard", len(heard))
	}
}

// The swell of the drum rings on longer than its repeats.
func TestDrumSwells(t *testing.T) {
	in := append(guitar(0.5, 220), make([]float32, 4*Rate)...)
	var left [2]float64
	for mode := range left {
		out := playWith(Find("drum-echo"), Find("drum-echo").New(), in, 120, map[string]float32{"mode": float32(mode), "mix": 100})
		left[mode] = energy(out, 3, 4) / energy(out, 0.3, 1)
	}
	if left[1] < 3*left[0] {
		t.Errorf("%.2g is left of the swell and %.2g of the repeats", left[1], left[0])
	}
}

// The square and the random wave of the rack bend the pitch by a semitone at most,
// however slow they are.
func TestRackSteps(t *testing.T) {
	for wave := float32(1); wave <= 2; wave++ {
		for _, rate := range []float32{0.3, 3} {
			out := playWith(Find("rack-delay"), Find("rack-delay").New(), sine(440, 0.3, 8*Rate), 120,
				map[string]float32{"wave": wave, "rate": rate, "depth": 100, "feedback": 0, "mix": 100})
			least, most := 1000.0, 0.0
			for at := 2 * Rate; at+Rate/20 <= len(out); at += Rate / 20 {
				var turns float64
				for i := at + 1; i < at+Rate/20; i++ {
					if out[i-1] < 0 && out[i] >= 0 {
						turns++
					}
				}
				least, most = min(least, turns), max(most, turns)
			}
			if least < 20 || most > 24 || least == most { // 22 turns, and one for where they begin
				t.Errorf("wave %v at %v Hz: %v to %v turns of 22", wave, rate, least, most)
			}
		}
	}
}

// A phrase comes back from the tape as loud as it was, whatever becomes of it later.
func TestTapeLoopReturns(t *testing.T) {
	in := append(guitar(1, 110), make([]float32, 2*Rate)...)
	for _, layers := range []float32{0, 75, 100} {
		out := playWith(Find("tape-loop"), Find("tape-loop").New(), in, 120, map[string]float32{"time": 2, "feedback": layers, "mix": 100})
		if louder := 10 * math.Log10(energy(out, 2, 3)/energy(in, 0, 1)); math.Abs(louder) > 3 {
			t.Errorf("with %v %% of layers it is %.1f dB louder", layers, louder)
		}
	}
}

// However softly one plays, the wall of fuzz stays as far behind the guitar.
func TestFuzzReverbFollows(t *testing.T) {
	var levels [2]float64
	for i, gain := range []float32{1, 0.1} {
		in := guitar(3, 110, 165, 220)
		for j := range in {
			in[j] *= gain
		}
		left, _ := tailOf("fuzz-reverb", in, map[string]float32{"fuzz": 48})
		levels[i] = 10 * math.Log10(energy(left, 1, 3)/energy(in, 1, 3))
	}
	if math.Abs(levels[0]-levels[1]) > 4 {
		t.Errorf("loud it is %.1f dB above the guitar, and softly %.1f", levels[0], levels[1])
	}
}

// The wall of fuzz stands on after a chord is muted, when a clean tail has sunk.
func TestFuzzReverbHolds(t *testing.T) {
	in := append(guitar(2, 110, 165, 220), make([]float32, 2*Rate)...)
	var left [2]float64
	for i, fuzz := range []float32{0, 30} {
		out, _ := tailOf("fuzz-reverb", in, map[string]float32{"fuzz": fuzz})
		left[i] = 10 * math.Log10(energy(out, 3, 3.25)/energy(out, 1, 2))
	}
	if left[1] < left[0]+8 {
		t.Errorf("after a second %.1f dB are left of the fuzz and %.1f without", left[1], left[0])
	}
}

// On hold a loop stays as it is, and else it is gone half a minute after the last
// note and does not come back with the next.
func TestTapeLoopHoldsAndForgets(t *testing.T) {
	kind := Find("tape-loop")
	in := append(guitar(2, 110), make([]float32, 40*Rate)...)
	in = append(in, guitar(1, 110)...)
	hold := func(on bool) []float32 {
		return play(kind.New(), kind, in, func(frame int, knobs []float32) {
			knobs[0], knobs[3] = 2, 100
			if on && frame >= 2*Rate {
				knobs[6] = 1
			}
		})
	}
	held := hold(true)
	if early, late := energy(held, 2.5, 4.5), energy(held, 38.5, 40.5); math.Abs(10*math.Log10(late/early)) > 0.2 {
		t.Errorf("on hold %.3g becomes %.3g", early, late)
	}
	if left := energy(hold(false), 42.1, 43); left > 1e-6 {
		t.Errorf("%.2g of what was forgotten comes back", left)
	}
}

// The strings of the piano ring on at the notes that were played, and not between.
func TestOpenPianoRingsInTune(t *testing.T) {
	in := append(guitar(1, 220), make([]float32, 2*Rate)...)
	left, _ := tailOf("open-piano", in, map[string]float32{"detune": 0, "board": 0})
	left = left[3*Rate/2:]
	if at, beside := energy(around(left, 220, 40), 0, 1.5), energy(around(left, 226.4, 40), 0, 1.5); at < 5*beside {
		t.Errorf("%.2g at 220 Hz and %.2g a quarter tone above", at, beside)
	}
}

// A tail melts the way that its knob is turned.
func TestMeltingSlides(t *testing.T) {
	note := make([]float32, 3*Rate)
	for i := range Rate / 2 {
		note[i] = 0.3 * float32(math.Sin(2*math.Pi*440*float64(i)/Rate)*math.Sin(2*math.Pi*float64(i)/Rate))
	}
	for _, slide := range []float32{-60, 60} {
		left, _ := tailOf("melting-reverb", note, map[string]float32{"slide": slide})
		tone := loudestTone(left[3*Rate/2:])
		if (tone < 440) != (slide < 0) || math.Abs(tone-440) < 25 {
			t.Errorf("at %v, 440 Hz has become %.0f Hz after a second", slide, tone)
		}
	}
}
