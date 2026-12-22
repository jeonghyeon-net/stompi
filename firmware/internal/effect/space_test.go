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
