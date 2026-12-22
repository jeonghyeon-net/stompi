package effect

import (
	"math"
	"testing"
)

// mine are the kinds of this file's blocks.
var mine = []string{"chorus", "flanger", "phaser", "tremolo", "vibrato", "wah", "vibe", "rotary", "harmonic", "ring",
	"dimension", "ensemble", "jet", "barber", "panner", "slicer", "warble", "frequency"}

// swept are those with a rate, and where it is.
var swept = map[string]func(Stereo) *lfo{
	"chorus":   func(b Stereo) *lfo { return &b.(*chorus).lfo },
	"flanger":  func(b Stereo) *lfo { return &b.(*flanger).lfo },
	"phaser":   func(b Stereo) *lfo { return &b.(*phaser).lfo },
	"tremolo":  func(b Stereo) *lfo { return &b.(*tremolo).lfo },
	"vibrato":  func(b Stereo) *lfo { return &b.(*vibrato).lfo },
	"vibe":     func(b Stereo) *lfo { return &b.(*vibe).lfo },
	"harmonic": func(b Stereo) *lfo { return &b.(*harmonic).lfo },
	"ring":     func(b Stereo) *lfo { return &b.(*ring).lfo },
	"ensemble": func(b Stereo) *lfo { return &b.(*ensemble).lfo },
	"jet":      func(b Stereo) *lfo { return &b.(*jet).lfo },
	"barber":   func(b Stereo) *lfo { return &b.(*barber).lfo },
	"panner":   func(b Stereo) *lfo { return &b.(*panner).lfo },
	"slicer":   func(b Stereo) *lfo { return &b.(*slicer).lfo },
	"warble":   func(b Stereo) *lfo { return &b.(*warble).lfo },
}

// knob returns the index of a kind's knob.
func knob(t *testing.T, k *Kind, name string) int {
	t.Helper()
	for i, p := range k.Params {
		if p.Name == name {
			return i
		}
	}
	t.Fatalf("%s has no knob %s", k.Name, name)
	return -1
}

// note returns the index of a note in Notes.
func note(name string) float32 {
	for i, n := range Notes {
		if n == name {
			return float32(i)
		}
	}
	panic(name)
}

func sine(hz, level float64, frames int) []float32 {
	x := make([]float32, frames)
	for i := range x {
		x[i] = float32(level * math.Sin(2*math.Pi*hz*float64(i)/Rate))
	}
	return x
}

// run plays a sound through a new block with some knobs set, at a tempo.
func run(t *testing.T, name string, in []float32, tempo float32, set map[string]float32) []float32 {
	t.Helper()
	k := Find(name)
	return runBlock(t, k, k.New(), in, tempo, set)
}

func runBlock(t *testing.T, k *Kind, b Block, in []float32, tempo float32, set map[string]float32) []float32 {
	t.Helper()
	p := k.Defaults()
	for n, v := range set {
		p[knob(t, k, n)] = v
	}
	out := append([]float32(nil), in...)
	ctx := Context{Tempo: tempo}
	for n := 0; n+Frames <= len(out); n += Frames {
		b.Process(out[n:n+Frames], p, &ctx)
	}
	return out
}

// period returns the mean time, in seconds, between the rises of x through
// the middle of its range.
func period(x []float32) float64 {
	lo, hi := x[0], x[0]
	for _, v := range x {
		lo, hi = min(lo, v), max(hi, v)
	}
	mid := (lo + hi) / 2
	first, last, n := -1, -1, 0
	for i := 1; i < len(x); i++ {
		if x[i-1] < mid && x[i] >= mid {
			if first < 0 {
				first = i
			} else {
				n++
			}
			last = i
		}
	}
	if n == 0 {
		return 0
	}
	return float64(last-first) / float64(n) / Rate
}

// roughness is the largest third difference of x: a click stands out in it,
// while a low sine and a slow sweep make little of it.
func roughness(x []float32) float64 {
	var most float64
	for i := 3; i < len(x); i++ {
		d := float64(x[i] - 3*x[i-1] + 3*x[i-2] - x[i-3])
		most = max(most, math.Abs(d))
	}
	return most
}

// switchClicks turns a switch between every pair of its settings and
// back every 50 ms while a sine plays, and fails if that is rougher than any
// setting held.
func switchClicks(t *testing.T, name, param string, set map[string]float32) {
	t.Helper()
	k := Find(name)
	i := knob(t, k, param)
	in := sine(220, 0.5, Rate)
	var steady float64
	for c := range k.Params[i].Choices {
		set[param] = float32(c)
		steady = max(steady, roughness(run(t, name, in, 120, set)[Rate/4:]))
	}
	b := k.New()
	p := k.Defaults()
	for n, v := range set {
		p[knob(t, k, n)] = v
	}
	out := append([]float32(nil), in...)
	ctx := Context{Tempo: 120}
	choices := len(k.Params[i].Choices)
	for n := 0; n+Frames <= len(out); n += Frames {
		if step := n / (Rate / 20); step%2 == 1 {
			p[i] = float32(step / 2 % choices)
		} else {
			p[i] = float32((step/2 + 1) % choices)
		}
		b.Process(out[n:n+Frames], p, &ctx)
	}
	if r := roughness(out[Rate/4:]); r > 2*steady {
		t.Errorf("%s: switching the %s is %.1f times as rough as holding it", name, param, r/steady)
	}
}

func TestModulationAllocs(t *testing.T) {
	for _, name := range mine {
		k := Find(name)
		b, p, x := k.New(), k.Defaults(), sine(220, 0.5, Frames)
		ctx := Context{Tempo: 120}
		if n := testing.AllocsPerRun(100, func() { b.Process(x, p, &ctx) }); n != 0 {
			t.Errorf("%s allocates %v times a block", name, n)
		}
	}
}

// TestModulationLoudness wants every block within 3 dB of what goes in, with
// its defaults.
func TestModulationLoudness(t *testing.T) {
	in := guitar(4, 82.4, 110, 146.8, 196, 246.9, 329.6)
	power := func(x []float32) (s float64) {
		for _, v := range x {
			s += float64(v) * float64(v)
		}
		return s
	}
	for _, name := range mine {
		out := run(t, name, in, 120, nil)
		if db := 10 * math.Log10(power(out)/power(in)); math.Abs(db) > 3 {
			t.Errorf("%s changes the level by %.1f dB", name, db)
		}
	}
}

// TestModulationRates wants every LFO at its rate knob, or at the note at
// the tempo, which may change while it plays.
func TestModulationRates(t *testing.T) {
	in := sine(220, 0.5, Rate/2)
	for name, at := range swept {
		k := Find(name)
		b := k.New()
		rate := func() float32 { return at(b.(*widened).Stereo).hz.Value }
		runBlock(t, k, b, in, 120, map[string]float32{"rate": 3, "sync": 0})
		if r := rate(); math.Abs(float64(r)-3) > 0.01 {
			t.Errorf("%s at 3 Hz runs at %v Hz", name, r)
		}
		runBlock(t, k, b, in, 90, map[string]float32{"sync": note("1/4.")})
		if r, want := rate(), 1/(1.5*60/90.0); math.Abs(float64(r)-want) > 0.01 {
			t.Errorf("%s at 90 BPM for 1/4. runs at %v Hz, want %v", name, r, want)
		}
	}
}

// response returns the level in dB of a block held still at each frequency,
// from its impulse response once its knobs have settled.
func response(t *testing.T, name string, set map[string]float32, hz []float64) []float64 {
	t.Helper()
	in := make([]float32, Rate/2)
	// small, so that soft clippers stay out of the way
	in[Rate*3/10] = 0.01
	h := run(t, name, in, 120, set)[Rate*3/10:]
	db := make([]float64, len(hz))
	for j, f := range hz {
		var re, im float64
		for n, v := range h {
			w := 2 * math.Pi * f * float64(n) / Rate
			re += float64(v) * math.Cos(w)
			im -= float64(v) * math.Sin(w)
		}
		db[j] = 10*math.Log10(re*re+im*im+1e-20) + 40
	}
	return db
}

// spread returns frequencies from 20 Hz to 20 kHz, evenly in octaves.
func spread(n int) []float64 {
	hz := make([]float64, n)
	for i := range hz {
		hz[i] = 20 * math.Pow(1000, float64(i)/float64(n-1))
	}
	return hz
}

// pitches returns the frequency of each half cycle of x, from its zero
// crossings.
func pitches(x []float32) []float64 {
	var hz []float64
	last := -1.0
	for i := 1; i < len(x); i++ {
		if (x[i-1] < 0) != (x[i] < 0) {
			at := float64(i-1) + float64(x[i-1]/(x[i-1]-x[i]))
			if last >= 0 {
				hz = append(hz, Rate/(2*(at-last)))
			}
			last = at
		}
	}
	return hz
}

// bend returns how far, in cents, the pitch of x goes down and up from hz.
func bend(x []float32, hz float64) (down, up float64) {
	for _, f := range pitches(x) {
		c := 1200 * math.Log2(f/hz)
		down, up = min(down, c), max(up, c)
	}
	return down, up
}

// TestModulationKnobs turns every knob from one end to the other every
// 100 ms while a sine plays: the sound may glide but must not click.
func TestModulationKnobs(t *testing.T) {
	in := sine(220, 0.5, 2*Rate)
	for _, name := range mine {
		k := Find(name)
		for i, param := range k.Params {
			if param.Choices != nil {
				continue
			}
			b, p := k.New(), k.Defaults()
			out := append([]float32(nil), in...)
			ctx := Context{Tempo: 120}
			for n := 0; n+Frames <= len(out); n += Frames {
				p[i] = param.Min
				if n/(Rate/10)%2 == 1 {
					p[i] = param.Max
				}
				b.Process(out[n:n+Frames], p, &ctx)
			}
			// no rougher than it is with the knob at rest at an end
			held := 0.02
			for _, v := range []float32{param.Min, param.Max} {
				held = max(held, 1.5*roughness(run(t, name, in[:Rate], 120, map[string]float32{param.Name: v})[Rate/10:]))
			}
			if r := roughness(out[Rate/10:]); r > held {
				t.Errorf("%s: turning the %s makes a roughness of %.3f", name, param.Name, r)
			}
		}
	}
}
