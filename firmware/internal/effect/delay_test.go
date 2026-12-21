package effect

import (
	"math"
	"slices"
	"testing"
)

// knobIndex returns the index of a knob of a kind.
func knobIndex(k *Kind, name string) int {
	return slices.IndexFunc(k.Params, func(p Param) bool { return p.Name == name })
}

// noteIndex returns the index of a length in Notes.
func noteIndex(name string) float32 { return float32(slices.Index(Notes, name)) }

// playWith plays a sound through a block of a kind with knobs set by name, at a
// tempo.
func playWith(k *Kind, b Block, in []float32, tempo float32, set map[string]float32) []float32 {
	p := k.Defaults()
	for name, v := range set {
		p[knobIndex(k, name)] = v
	}
	out := slices.Clone(in)
	ctx := Context{Tempo: tempo}
	for n := 0; n+64 <= len(out); n += 64 {
		b.Process(out[n:n+64], p, &ctx)
	}
	return out
}

// loudestFrame returns the frame of the loudest sample from a frame on.
func loudestFrame(x []float32, from int) int {
	at := from
	for i := from; i < len(x); i++ {
		if math.Abs(float64(x[i])) > math.Abs(float64(x[at])) {
			at = i
		}
	}
	return at
}

func TestDelayTimes(t *testing.T) {
	k := Find("delay")
	for _, c := range []struct {
		tempo float32
		sync  string
		ms    float32
		want  float64 // seconds
	}{
		{120, "free", 20, 0.02},
		{120, "free", 400, 0.4},
		{120, "free", 1234, 1.234},
		{120, "free", 2000, 2},
		{120, "1/4", 0, 0.5},
		{120, "1/8.", 0, 0.375},
		{120, "1/8t", 0, 1.0 / 6},
		{120, "1/1", 0, 2},
		{90, "1/4", 0, 2.0 / 3},
		{90, "1/4.", 0, 1},
		{90, "1/4t", 0, 4.0 / 9},
		{90, "1/16t", 0, 1.0 / 9},
		{90, "5/16", 0, 5.0 / 6},
		{90, "1/1", 0, 4.0 / 3}, // 2.67 s is too long: halved
	} {
		in := make([]float32, 3*Rate)
		in[1000] = 1
		out := playWith(k, k.New(), in, c.tempo, map[string]float32{"mode": 0, "sync": noteIndex(c.sync), "time": max(c.ms, 20), "feedback": 0, "mix": 100})
		// where the echo starts: the filters of the repeats spread it after
		got, top := 1001, math.Abs(float64(out[loudestFrame(out, 1001)]))
		for math.Abs(float64(out[got])) < 0.2*top {
			got++
		}
		got -= 1000
		if want := c.want * Rate; math.Abs(float64(got)-want) > 1 {
			t.Errorf("%s at %v BPM (%v ms): %d frames, want %.1f", c.sync, c.tempo, c.ms, got, want)
		}
	}
}

// largestStep returns the largest step between frames.
func largestStep(x []float32) (most float64) {
	for i := 1; i < len(x); i++ {
		most = max(most, math.Abs(float64(x[i]-x[i-1])))
	}
	return most
}

func TestDelayTempoChangeDoesNotClick(t *testing.T) {
	k := Find("delay")
	// a low sine, whose steps between frames are small: a click stands out
	in := make([]float32, 6*Rate)
	for i := range in {
		in[i] = 0.5 * float32(math.Sin(2*math.Pi*110*float64(i)/Rate))
	}
	for mode := range 3 {
		b := k.New()
		p := k.Defaults()
		p[knobIndex(k, "mode")], p[knobIndex(k, "sync")], p[knobIndex(k, "feedback")] = float32(mode), noteIndex("1/8."), 60
		ctx := Context{Tempo: 120}
		out := slices.Clone(in)
		for n := 0; n+64 <= len(out); n += 64 {
			if n == 2*Rate {
				ctx.Tempo = 90
			}
			if n == 4*Rate {
				p[knobIndex(k, "time")], p[knobIndex(k, "sync")] = 1200, 0
			}
			b.Process(out[n:n+64], p, &ctx)
		}
		// the dry sine steps by up to 0.0072, its echoes add to that
		if j := largestStep(out[Rate:]); j > 0.03 {
			t.Errorf("mode %d steps by %.4f", mode, j)
		}
	}
}

func TestDelayFeedbackStaysBounded(t *testing.T) {
	k := Find("delay")
	for mode := range 3 {
		for _, ms := range []float32{20, 150, 2000} {
			in := guitar(1, 110)
			in = append(in, make([]float32, 59*Rate)...)
			out := playWith(k, k.New(), in, 120, map[string]float32{"mode": float32(mode), "time": ms, "feedback": 100, "mix": 100, "low": 20, "high": 20000})
			if p := peak(out); p > 1.5 {
				t.Errorf("mode %d at %v ms reaches %.2f", mode, ms, p)
			}
			if p := peak(out[len(out)-Rate:]); p > 1e-4 {
				t.Errorf("mode %d at %v ms still makes %.1f dB after a minute", mode, ms, 20*math.Log10(p))
			}
		}
	}
}

func TestTimeBlocksDoNotAllocate(t *testing.T) {
	for _, name := range []string{"delay", "reverb", "octaver"} {
		k := Find(name)
		b, p := k.New(), k.Defaults()
		x := guitar(0.1, 110)[:64]
		ctx := Context{Tempo: 120}
		if n := testing.AllocsPerRun(100, func() { b.Process(x, p, &ctx) }); n != 0 {
			t.Errorf("%s allocates %v times a block", name, n)
		}
	}
}
