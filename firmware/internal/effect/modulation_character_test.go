package effect

import (
	"math"
	"testing"
)

// Knobs of the modulation that need others.
func init() {
	setup("slicer", "rate", map[string]float32{"sync": 0})
	setup("rotary", "slow", map[string]float32{"speed": 0})
}

// sidesOf plays a sound through a new block and returns its two sides.
func sidesOf(t *testing.T, name string, l, r []float32, size int, set map[string]float32) ([]float32, []float32) {
	k := Find(name)
	b, p := k.New().(Stereo), k.Defaults()
	for n, v := range set {
		p[knob(t, k, n)] = v
	}
	l, r = append([]float32(nil), l...), append([]float32(nil), r...)
	for at := 0; at < len(l); at += size {
		to := min(at+size, len(l))
		b.ProcessStereo(l[at:to], r[at:to], p, &Context{Tempo: 120})
	}
	return l, r
}

// toneIn returns the level of a frequency.
func toneIn(x []float32, hz float64) float64 {
	var re, im float64
	for i, v := range x {
		s, c := math.Sincos(2 * math.Pi * hz * float64(i) / Rate)
		re += float64(v) * c
		im += float64(v) * s
	}
	return 2 * math.Hypot(re, im) / float64(len(x))
}

// The modulation widens a mono sound, but keeps the sides of a stereo one
// apart. A tremolo throbs on both sides at once until it is told not to.
func TestModulationStereo(t *testing.T) {
	in, none := guitar(2, 110, 196), make([]float32, 2*Rate)
	for name := range swept {
		l, r := sidesOf(t, name, in, in, Frames, nil)
		d := make([]float32, len(l))
		for i := range d {
			d[i] = l[i] - r[i]
		}
		if wide := rootMeanSquare(d) / rootMeanSquare(l); name != "tremolo" && wide < 0.1 {
			t.Errorf("%s: the sides differ by %.3f only", name, wide)
		}
		if _, r = sidesOf(t, name, in, none, Frames, nil); peak(r) > 1e-6 {
			t.Errorf("%s: the left leaks into the right", name)
		}
	}
}

// Any number of frames makes about the same sound.
func TestModulationSizes(t *testing.T) {
	in := guitar(0.5, 110)
	for _, name := range mine[6:] {
		want, _ := sidesOf(t, name, in, in, Frames, nil)
		for _, size := range []int{1, 7, 100, 256} {
			got, _ := sidesOf(t, name, in, in, size, nil)
			if a, b := rootMeanSquare(got), rootMeanSquare(want); peak(got) > 4 || a > 1.5*b || a < b/1.5 {
				t.Errorf("%s: %d frames at a time make %.3f, 64 make %.3f", name, size, a, b)
			}
		}
	}
}

func TestModulationSwitches(t *testing.T) {
	for name, param := range map[string]string{"flanger": "polarity", "vibe": "mode", "rotary": "speed", "ring": "wave",
		"dimension": "mode", "jet": "polarity", "barber": "direction", "panner": "shape", "slicer": "pattern", "frequency": "direction"} {
		k := Find(name)
		i, n := knob(t, k, param), 0
		out := play(k.New(), k, sine(220, 0.5, Rate), func(at int, p []float32) {
			if at/(Rate/20) != n {
				n++
				p[i] = float32(n % len(k.Params[i].Choices))
			}
		})
		held := 0.002
		for c := range k.Params[i].Choices {
			held = max(held, 1.5*roughness(run(t, name, sine(220, 0.5, Rate), 120, map[string]float32{param: float32(c)})[Rate/4:]))
		}
		if r := roughness(out[Rate/4:]); r > held {
			t.Errorf("%s: switching the %s makes a roughness of %.4f", name, param, r)
		}
	}
}

func TestFrequencyShift(t *testing.T) {
	for way, want := range []float64{540, 340} {
		x := run(t, "frequency", sine(440, 0.3, 2*Rate), 120, map[string]float32{"shift": 100, "direction": float32(way), "feedback": 0, "mix": 100})[Rate:]
		if a, rest := toneIn(x, want), max(toneIn(x, 440), toneIn(x, 880-want)); a < 0.28 || rest > 0.005 {
			t.Errorf("at %v Hz %.3f, elsewhere %.4f", want, a, rest)
		}
	}
}

func TestRingBands(t *testing.T) {
	x := run(t, "ring", sine(300, 0.3, 2*Rate), 120, map[string]float32{"carrier": 1000, "depth": 0, "spread": 0, "tone": 16000, "mix": 100})[Rate:]
	if up, down, rest := toneIn(x, 1300), toneIn(x, 700), max(toneIn(x, 300), toneIn(x, 1000)); up < 0.2 || down < 0.2 || rest > 0.002 {
		t.Errorf("up %.3f, down %.3f, elsewhere %.4f", up, down, rest)
	}
}

// Where the two tapes meet they cancel, and neither is late.
func TestJetZero(t *testing.T) {
	still := map[string]float32{"depth": 0, "offset": 0, "tone": 16000, "mix": 100}
	in := sine(440, 0.5, Rate)
	if p := peak(run(t, "jet", in, 120, still)[Rate/2:]); p > 0.03 {
		t.Errorf("they leave %.3f", p)
	}
	still["polarity"] = 0
	out := run(t, "jet", in, 120, still)[Rate/2:]
	for i := 2; i < 1000; i++ {
		if d := math.Abs(float64(out[i]/1.8 - in[Rate/2+i-2])); d > 0.02 {
			t.Fatalf("off by %.3f", d)
		}
	}
}

func TestRotaryInertia(t *testing.T) {
	k, b := Find("rotary"), newRotary()
	in := make([]float32, Rate/2)
	horn, drum := &b.rotors[0].hz, &b.rotors[1].hz
	runBlock(t, k, wide(b), in, 120, nil)
	if *horn < 4 || *horn > 6 || *drum < 1 || *drum > 3 {
		t.Errorf("after half a second the horn turns at %.1f Hz and the drum at %.1f", *horn, *drum)
	}
	for range 40 {
		runBlock(t, k, wide(b), in, 120, map[string]float32{"speed": 2})
	}
	if *horn > 0.01 || *drum > 0.02 {
		t.Errorf("the brake leaves them at %.3f and %.3f Hz", *horn, *drum)
	}
}

func TestSlicerPattern(t *testing.T) {
	x := run(t, "slicer", steady(4), 120, map[string]float32{"pattern": 1, "spread": 0})[Rate:]
	if got := period(x); math.Abs(got-0.25) > 0.001 {
		t.Errorf("eighths at 120 BPM every %.4f s", got)
	}
}
