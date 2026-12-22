package effect

import (
	"math"
	"testing"
)

// decibelSine returns a sine of a level in dB, as the mean of its square.
func decibelSine(decibels, seconds float64) []float32 {
	return sine(1000, math.Sqrt2*math.Pow(10, decibels/20), int(seconds*Rate))
}

func TestGate(t *testing.T) {
	kind := Find("noise-gate")
	values := map[string]float32{"threshold": -60, "hysteresis": 6, "hold": 20, "release": 150, "range": -60}
	set := with(kind, values)
	gain := func(samples, output []float32) float64 {
		return 20 * math.Log10(rootMeanSquare(output)/rootMeanSquare(samples))
	}
	// with the threshold at -60 dB and the hysteresis at 6 dB: a note above
	// opens it, and one below the threshold less the hysteresis is cut by
	// the range
	for _, test := range []struct{ decibels, want float64 }{{-50, 0}, {-70, -60}} {
		in := decibelSine(test.decibels, 1)
		out := play(kind.New(), kind, in, set)
		if g := gain(in[Rate/2:], out[Rate/2:]); math.Abs(g-test.want) > 0.5 {
			t.Errorf("at %v dB it gives %.1f dB, not %v", test.decibels, g, test.want)
		}
	}
	// between the two it stays as it was: shut from silence, open after a
	// note
	between := decibelSine(-63, 1)
	out := play(kind.New(), kind, between, set)
	if g := gain(between[Rate/2:], out[Rate/2:]); g > -59 {
		t.Errorf("from silence, -63 dB opens it: %.1f dB", g)
	}
	in := append(decibelSine(-50, 0.5), between...)
	out = play(kind.New(), kind, in, set)
	if g := gain(in[Rate:], out[Rate:]); math.Abs(g) > 0.1 {
		t.Errorf("after a note, -63 dB closes it: %.1f dB", g)
	}
	// a note that dies past the threshold closes it once, without chatter
	block := kind.New()
	inner := block.(*link).leveller.(*noiseGate)
	closes, open := 0, false
	note := make([]float32, 3*Rate)
	for i := range note {
		note[i] = float32(0.01 * math.Exp(-float64(i)/Rate*3) * math.Sin(2*math.Pi*82.4*float64(i)/Rate) * (1 + 0.3*math.Sin(2*math.Pi*5*float64(i)/Rate)))
	}
	play(block, kind, note, func(frame int, knobs []float32) {
		set(frame, knobs)
		if open && !inner.open {
			closes++
		}
		open = inner.open
	})
	if closes != 1 || inner.open {
		t.Errorf("a dying note closed it %d times", closes)
	}
	// with a hold of 50 ms and a release of 100 ms, it closes after the hold
	// and falls by 63% of the range in the release
	in = append(decibelSine(-30, 0.5), make([]float32, Rate/2)...)
	quiet := Rate/2 + int(0.005*Rate) // the detector takes some 5 ms to fall
	var level [2]float32
	values["hold"], values["release"] = 50, 100
	block = kind.New()
	gate := block.(*link).leveller.(*noiseGate)
	play(block, kind, in, func(frame int, knobs []float32) {
		set(frame, knobs)
		switch frame / Frames {
		case (quiet + int(0.04*Rate)) / Frames:
			level[0] = gate.level
		case (quiet + int(0.16*Rate)) / Frames:
			level[1] = gate.level
		}
	})
	if level[0] < -0.01 || level[1] > -30 || level[1] < -45 {
		t.Errorf("40 ms after the sound it is at %.1f dB, and 160 ms after at %.1f dB", level[0], level[1])
	}
}
