package effect

import (
	"math"
	"testing"
)

// The knobs that shape a cut need one to shape.
func init() {
	deep := map[string]float32{"threshold": -55, "ratio": 20, "release": 60, "makeup": 25}
	setup("compressor", "attack", deep)
	setup("compressor", "low-cut", map[string]float32{"threshold": -50, "ratio": 20, "release": 60, "makeup": 25})
	setup("compressor", "release", map[string]float32{"threshold": -55, "ratio": 20, "makeup": 25})
	setup("compressor", "knee", map[string]float32{"threshold": -25, "ratio": 20, "release": 60})
	setup("transistor-compressor", "attack", map[string]float32{"input": 40, "release": 60, "ratio": 2, "grit": 0})
	setup("transistor-compressor", "release", map[string]float32{"input": 40})
	setup("sustainer", "attack", map[string]float32{"sustain": 100, "release": 60})
	setup("sustainer", "release", map[string]float32{"sustain": 100})
	setup("noise-gate", "hysteresis", map[string]float32{"threshold": -28, "release": 10})
	setup("noise-gate", "attack", map[string]float32{"threshold": -28, "hysteresis": 0, "hold": 0})
	setup("noise-gate", "hold", map[string]float32{"threshold": -20, "hysteresis": 0, "release": 10})
	setup("noise-gate", "release", map[string]float32{"threshold": -20, "hysteresis": 0, "hold": 0})
	setup("noise-gate", "range", map[string]float32{"threshold": -20})
	setup("parametric-equalizer", "frequency1", map[string]float32{"gain1": 15})
	setup("parametric-equalizer", "frequency2", map[string]float32{"gain2": 15})
	setup("parametric-equalizer", "quality2", map[string]float32{"gain2": 15})
	setup("parametric-equalizer", "frequency3", map[string]float32{"gain3": 15})
	setup("parametric-equalizer", "quality3", map[string]float32{"gain3": 15, "frequency3": 700})
	setup("parametric-equalizer", "frequency4", map[string]float32{"gain4": 15})
	setup("multi-band-compressor", "high", map[string]float32{"gain2": -6, "gain3": 24})
	hum := map[string]float32{"harmonics": notches, "width": 60}
	setup("hum", "mains", hum)
	setup("hum", "harmonics", hum)
	setup("hum", "depth", hum)
	setup("hum", "width", hum)
	// a guitar without hum should come out as it went in, and TestHum adds some
	neutral["hum"], neutral["stereo"] = true, true
}

// both plays a sound for either side through a block that makes stereo.
func both(b Block, k *Kind, l, r []float32, values map[string]float32) ([]float32, []float32) {
	l, r = append([]float32(nil), l...), append([]float32(nil), r...)
	p, ctx := k.Defaults(), Context{Tempo: 120}
	for name, v := range values {
		p[k.index(name)] = v
	}
	for n := 0; n+Frames <= len(l); n += Frames {
		b.(Stereo).ProcessStereo(l[n:n+Frames], r[n:n+Frames], p, &ctx)
	}
	return l, r
}

// The shared test hears the sum of both sides, in which what these do cancels
// by design: here each side is heard, and the sum too.
func TestStereoKnobsAreHeard(t *testing.T) {
	late := append(make([]float32, Rate/3), testSound...)[:len(testSound)]
	for _, name := range []string{"widener", "stereo"} {
		k := Find(name)
		right := testSound
		if name == "stereo" {
			right = late
		}
		hear := func(l, r []float32) (all [3]picture) {
			mid := make([]float32, len(l))
			for i := range l {
				mid[i] = (l[i] + r[i]) / 2
			}
			return [3]picture{listen(l), listen(r), listen(mid)}
		}
		apart := func(a, b [3]picture) (most float64) {
			for i := range a {
				most = max(most, apart(a[i], b[i]))
			}
			return most
		}
		if d := apart(hear(testSound, right), hear(both(k.New(), k, testSound, right, nil))); !neutral[name] && d < 2 {
			t.Errorf("%s sounds like nothing: %.1f dB", name, d)
		}
		for _, param := range k.Params {
			at := func(v float32) [3]picture {
				return hear(both(k.New(), k, testSound, right, map[string]float32{param.Name: v}))
			}
			values := []float32{param.Min, (param.Min + param.Max) / 2, param.Max}
			if param.Log {
				values[1] = float32(math.Sqrt(float64(param.Min) * float64(param.Max)))
			}
			least := 1.0
			if param.Choices != nil {
				values, least = nil, 1.5
				for c := range param.Choices {
					values = append(values, float32(c))
				}
			}
			for i, v := range values {
				for _, w := range values[:i] {
					d := apart(at(v), at(w))
					if *table {
						t.Logf("%s %s: %.1f dB between %v and %v", name, param.Name, d, w, v)
					}
					if d < least || param.Choices == nil && w == param.Min && v == param.Max && d < 3 {
						t.Errorf("%s %s: only %.1f dB between %v and %v", name, param.Name, d, w, v)
					}
				}
			}
		}
	}
}

// Added up to mono, the widener gives back the sound that came in.
func TestWidenerMono(t *testing.T) {
	k := Find("widener")
	l, r := both(k.New(), k, testSound, testSound, nil)
	gain := (l[Rate] + r[Rate]) / 2 / testSound[Rate]
	var side float64
	for i := range l {
		if i > Rate/2 && math.Abs(float64((l[i]+r[i])/2-gain*testSound[i])) > 1e-4 {
			t.Fatalf("frame %d: the sum is %v, not %v", i, (l[i]+r[i])/2, gain*testSound[i])
		}
		side += math.Abs(float64(l[i] - r[i]))
	}
	if side == 0 || gain < 0.6 {
		t.Errorf("sides differ by %v, sum at %v", side, gain)
	}
}

func TestLevelPhase(t *testing.T) {
	k := Find("level")
	in := sine(440, 0.1, Rate)
	out := play(k.New(), k, in, with(k, map[string]float32{"phase": 1}))
	for i := Rate / 2; i < Rate; i++ {
		if math.Abs(float64(out[i]+in[i])) > 1e-4 {
			t.Fatalf("%v became %v", in[i], out[i])
		}
	}
}

// The gain of every linked block is the same on both sides, and a loud side
// turns a quiet one down.
func TestLinked(t *testing.T) {
	quiet := make([]float32, len(testSound))
	for i, v := range testSound {
		quiet[i] = 0.01 * v
	}
	for _, name := range []string{"noise-gate", "compressor", "optical-compressor", "transistor-compressor", "sustainer", "multi-band-compressor", "limiter", "swell", "transient"} {
		k := Find(name)
		if k == nil {
			t.Fatal(name)
		}
		l, r := both(k.New(), k, testSound, testSound, nil)
		mono := play(k.New(), k, testSound, nil)
		for i := range l {
			// a thread may flush denormals or not, which nobody hears
			if apart := max(l[i], r[i], mono[i]) - min(l[i], r[i], mono[i]); apart > 1e-20 {
				t.Fatalf("%s: frame %d: left %v, right %v, mono %v", name, i, l[i], r[i], mono[i])
			}
		}
		l, r = both(k.New(), k, testSound, quiet, nil)
		if db := 20 * math.Log10(rootMeanSquare(l)/rootMeanSquare(r)); db < 25 {
			t.Errorf("%s: sides 40 dB apart come out %.1f dB apart", name, db)
		}
	}
}

// Nothing passes the ceiling, whatever comes in and however the drive turns.
func TestLimiterCeiling(t *testing.T) {
	k := Find("limiter")
	in := append([]float32(nil), testSound...)
	for i := Rate; i < len(in); i += 5003 {
		in[i] = 1 // clicks
	}
	out := play(k.New(), k, in, func(n int, p []float32) {
		p[0], p[1], p[2] = float32(n/Rate%4)*12, -10, 5
	})
	if p := 20 * math.Log10(peak(out)); p > -9.99 || p < -10.5 {
		t.Errorf("it reaches %.2f dB, not -10", p)
	}
	// it says it is late by a frame less than it looks ahead
	click := make([]float32, 256)
	click[100] = 0.01
	out = play(k.New(), k, click, nil)
	if out[100+ahead-1] == 0 || out[100] != 0 {
		t.Error("the delay is wrong")
	}
}

// With the crossovers anywhere and no cut, the three bands add up flat.
func TestMultibandFlat(t *testing.T) {
	k := Find("multi-band-compressor")
	for _, hz := range []float64{50, 100, 220, 700, 1800, 3000, 9000} {
		got := eqGain(k, hz, map[string]float32{"ratio": 1, "gain1": 0, "gain2": 0, "gain3": 0})
		if math.Abs(got) > 0.1 {
			t.Errorf("%v Hz: %.2f dB", hz, got)
		}
	}
}

// The optical cell lets go of its first half soon and of the rest slowly, the
// slower the longer it was lit.
func TestOptoRelease(t *testing.T) {
	k := Find("optical-compressor")
	left := func(lit float64) (soon, later float64) {
		in := sine(1000, 0.5, int((lit+1)*Rate))
		for i := int(lit * Rate); i < len(in); i++ {
			in[i] = 0
		}
		b, at := k.New(), int(lit*Rate)
		o := b.(*link).leveller.(*opto)
		var full float64
		play(b, k, in, func(n int, _ []float32) {
			cut := float64(o.fast + o.slow)
			switch {
			case n <= at:
				full = cut
			case n <= at+Rate/5:
				soon = cut / full
			default:
				later = cut / full
			}
		})
		return soon, later
	}
	short, _ := left(0.2)
	soon, later := left(3)
	if soon < 0.35 || soon > 0.6 || later < 0.2 || later > soon-0.05 || short > soon-0.05 {
		t.Errorf("after 0.2 s %.2f of the cut is left, after 1 s %.2f; of a short note %.2f", soon, later, short)
	}
}

// Every pick starts from nothing and rises over the time set.
func TestSwell(t *testing.T) {
	k := Find("swell")
	in := guitar(2, 110, 146.8)
	out := play(k.New(), k, in, with(k, map[string]float32{"attack": 400, "curve": 0}))
	level := func(x []float32, seconds float64) float64 {
		at := int(seconds * Rate)
		return rootMeanSquare(x[at : at+Rate/50])
	}
	for _, pick := range []float64{0, 1} {
		early := level(out, pick+0.02) / level(in, pick+0.02)
		late := level(out, pick+0.6) / level(in, pick+0.6)
		if early > 0.15 || late < 0.95 {
			t.Errorf("pick at %v s: %.2f of the level at first, %.2f later", pick, early, late)
		}
	}
}

// The tilt leaves its pivot alone and moves the ends apart.
func TestTilt(t *testing.T) {
	k := Find("tilt")
	for _, c := range []struct{ hz, want float64 }{{30, -9.7}, {700, 0}, {15000, 9.7}} {
		got := eqGain(k, c.hz, map[string]float32{"tilt": 10, "low": 0, "high": 0, "air": 0, "level": 0})
		if math.Abs(got-c.want) > 0.7 {
			t.Errorf("%v Hz: %.2f dB, not %v", c.hz, got, c.want)
		}
	}
}

// Hum and its harmonics go, a note between them stays, and nothing rings.
func TestHum(t *testing.T) {
	k := Find("hum")
	for mains, hz := range []float64{50, 60} {
		set := map[string]float32{"mains": float32(mains), "hiss": 0}
		for _, n := range []float64{1, 2, 3, 7, 12} {
			if got := eqGain(k, n*hz, set); got > -30 {
				t.Errorf("%v Hz: %.1f dB", n*hz, got)
			}
		}
		if got := eqGain(k, 3.5*hz, set); got < -1 {
			t.Errorf("between, at %v Hz: %.1f dB", 3.5*hz, got)
		}
	}
	// the hiss under a note that has died goes too
	noise := make([]float32, Rate)
	for i := range noise {
		noise[i] = 0.001 * (testSound[i%2000] + testSound[(i*7919)%20000])
	}
	if db := 20 * math.Log10(rootMeanSquare(play(k.New(), k, noise, nil))/rootMeanSquare(noise)); db > -6 {
		t.Errorf("hiss changes by %.1f dB", db)
	}
	in := append(sine(120, 0.3, Rate), make([]float32, Rate/2)...)
	out := play(k.New(), k, in, nil)
	if p := 20 * math.Log10(peak(out[Rate+Rate/5:])); p > -50 {
		t.Errorf("0.2 s after the hum it rings at %.0f dB", p)
	}
}

// What bends the wave may not fold back: of a high note, all that is not a
// harmonic stays far below.
func TestDynamicsAliasing(t *testing.T) {
	const hz = 4500
	for name, values := range map[string]map[string]float32{
		"optical-compressor": {"warmth": 100}, "transistor-compressor": {"grit": 100, "release": 500}, "sustainer": {"release": 1000}, "exciter": {"highs": 100, "lows": 100},
	} {
		out := settled(Find(name), hz, 0.3, values)
		loud := at(out, hz)
		for n := 6; n <= 9; n++ {
			fold := math.Abs(float64(n*hz) - Rate)
			if fold > Rate/2 {
				continue
			}
			if got := at(out, fold) - loud; got > -50 {
				t.Errorf("%s: harmonic %d folds back to %v Hz at %.0f dB", name, n, fold, got)
			}
		}
	}
}

// Turning any knob from end to end while a note sounds may glide but not
// click, except where a fast attack is what was asked for.
func TestDynamicsKnobs(t *testing.T) {
	in := sine(220, 0.2, 2*Rate)
	for _, name := range []string{"compressor", "optical-compressor", "transistor-compressor", "sustainer", "multi-band-compressor", "limiter", "swell", "transient", "tilt", "exciter", "hum", "widener", "stereo", "level", "graphic-equalizer", "parametric-equalizer"} {
		k := Find(name)
		for i, param := range k.Params {
			var steady float64
			for _, v := range []float32{param.Min, param.Max} {
				out := play(k.New(), k, in, func(_ int, p []float32) { p[i] = v })
				steady = max(steady, roughness(out[Rate:]))
			}
			out := play(k.New(), k, in, func(n int, p []float32) {
				p[i] = param.Min
				if n/(Rate/10)%2 == 1 {
					p[i] = param.Max
				}
			})
			if r := roughness(out[Rate/2:]); r > 1.5*steady+0.01 {
				t.Errorf("%s: turning the %s makes a roughness of %.4f, against %.4f held", name, param.Name, r, steady)
			}
		}
	}
}

func TestDynamicsAllocs(t *testing.T) {
	ctx := Context{Tempo: 120}
	for _, name := range []string{"noise-gate", "compressor", "optical-compressor", "transistor-compressor", "sustainer", "multi-band-compressor", "limiter", "swell", "transient", "tilt", "exciter", "hum", "widener", "stereo"} {
		k := Find(name)
		b, p, l, r := k.New(), k.Defaults(), sine(220, 0.5, Frames), sine(220, 0.5, Frames)
		if n := testing.AllocsPerRun(100, func() {
			b.Process(l, p, &ctx)
			if s, ok := b.(Stereo); ok {
				s.ProcessStereo(l, r, p, &ctx)
			}
		}); n != 0 {
			t.Errorf("%s allocates %v times a block", name, n)
		}
	}
}
