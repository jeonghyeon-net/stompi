package effect

import (
	"math"
	"testing"
)

// dbSine returns a sine whose level, as the mean of its square, is db.
func dbSine(db, seconds float64) []float32 {
	return sine(1000, math.Sqrt2*math.Pow(10, db/20), int(seconds*Rate))
}

func TestGate(t *testing.T) {
	k := Find("noise-gate")
	values := map[string]float32{"threshold": -60, "hysteresis": 6, "hold": 20, "release": 150, "range": -60}
	set := with(k, values)
	gain := func(x, y []float32) float64 { return 20 * math.Log10(rootMeanSquare(y)/rootMeanSquare(x)) }
	// with the threshold at -60 dB and the hysteresis at 6 dB: a note above
	// opens it, and one below the threshold less the hysteresis is cut by
	// the range
	for _, c := range []struct{ db, want float64 }{{-50, 0}, {-70, -60}} {
		in := dbSine(c.db, 1)
		out := play(k.New(), k, in, set)
		if g := gain(in[Rate/2:], out[Rate/2:]); math.Abs(g-c.want) > 0.5 {
			t.Errorf("at %v dB it gives %.1f dB, not %v", c.db, g, c.want)
		}
	}
	// between the two it stays as it was: shut from silence, open after a
	// note
	between := dbSine(-63, 1)
	out := play(k.New(), k, between, set)
	if g := gain(between[Rate/2:], out[Rate/2:]); g > -59 {
		t.Errorf("from silence, -63 dB opens it: %.1f dB", g)
	}
	in := append(dbSine(-50, 0.5), between...)
	out = play(k.New(), k, in, set)
	if g := gain(in[Rate:], out[Rate:]); math.Abs(g) > 0.1 {
		t.Errorf("after a note, -63 dB closes it: %.1f dB", g)
	}
	// a note that dies past the threshold closes it once, without chatter
	b := k.New()
	inner := b.(*link).leveller.(*gate)
	closes, open := 0, false
	note := make([]float32, 3*Rate)
	for i := range note {
		note[i] = float32(0.01 * math.Exp(-float64(i)/Rate*3) * math.Sin(2*math.Pi*82.4*float64(i)/Rate) * (1 + 0.3*math.Sin(2*math.Pi*5*float64(i)/Rate)))
	}
	play(b, k, note, func(n int, p []float32) {
		set(n, p)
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
	in = append(dbSine(-30, 0.5), make([]float32, Rate/2)...)
	quiet := Rate/2 + int(0.005*Rate) // the detector takes some 5 ms to fall
	var level [2]float32
	values["hold"], values["release"] = 50, 100
	b = k.New()
	g := b.(*link).leveller.(*gate)
	play(b, k, in, func(n int, p []float32) {
		set(n, p)
		switch n / Frames {
		case (quiet + int(0.04*Rate)) / Frames:
			level[0] = g.level
		case (quiet + int(0.16*Rate)) / Frames:
			level[1] = g.level
		}
	})
	if level[0] < -0.01 || level[1] > -30 || level[1] < -45 {
		t.Errorf("40 ms after the sound it is at %.1f dB, and 160 ms after at %.1f dB", level[0], level[1])
	}
}
