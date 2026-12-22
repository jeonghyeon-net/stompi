package effect

import (
	"math"
	"math/rand/v2"
	"os"
	"testing"
)

// A2 is a real model of an amp in both sizes, which comes with
// NeuralAmpModelerCore.
func a2(t *testing.T) (*Kind, Block) {
	data, err := os.ReadFile("../nam/testdata/core_example_A2.nam")
	if err != nil {
		t.Fatal(err)
	}
	k := Find("amp")
	b := k.New()
	if err := b.(Loader).Load("A2.nam", data); err != nil {
		t.Fatal(err)
	}
	return k, b
}

func TestAmpWithoutModel(t *testing.T) {
	k := Find("amp")
	in := guitar(0.5, 110)
	out := play(k.New(), k, in, nil)
	for i := range in {
		if out[i] != in[i] {
			t.Fatalf("without a model it changes frame %d", i)
		}
	}
	if err := k.New().(Loader).Load("bad.nam", []byte(`{"version":"0.5.4","architecture":"WaveNet","sample_rate":44100}`)); err == nil {
		t.Error("it loads a model without weights")
	}
}

func TestAmp(t *testing.T) {
	k, b := a2(t)
	in := guitar(4, 82.4, 110, 146.8, 196, 246.9, 329.6)
	r := rand.New(rand.NewPCG(5, 6))
	out := play(b, k, in, func(n int, p []float32) {
		if n%(Rate/20) < Frames {
			for i, param := range k.Params {
				p[i] = param.Min + r.Float32()*(param.Max-param.Min)
			}
		}
	})
	if p := peak(out); p > 64 || p < 0.01 {
		t.Errorf("with knobs turned at random it reaches %.2f", p)
	}
	p := k.Defaults()
	x := make([]float32, Frames)
	ctx := &Context{Tempo: 120}
	if n := testing.AllocsPerRun(100, func() {
		copy(x, in)
		b.Process(x, p, ctx)
	}); n != 0 {
		t.Errorf("Process allocates %v times", n)
	}
}

// step is the largest change from a frame to the next in the 100 ms from
// frame at.
func step(x []float32, at int) (most float64) {
	for i := at; i < at+Rate/10; i++ {
		most = max(most, math.Abs(float64(x[i]-x[i-1])))
	}
	return most
}

// Turning the size or the input must not click: the steps from a frame to
// the next, just after the turn, stay as they are there with the knob where
// it starts or where it ends.
func TestAmpDoesNotClick(t *testing.T) {
	in := guitar(1, 110, 82.4)
	for _, c := range []struct {
		name     string
		param    int
		from, to float32
	}{
		{"size", 3, 0, 1},
		{"size", 3, 1, 0},
		{"input", 0, 0, 12},
		{"input", 0, 6, -12},
	} {
		run := func(at int) []float32 {
			k, b := a2(t)
			return play(b, k, in, func(n int, p []float32) {
				p[c.param] = c.from
				if n >= at {
					p[c.param] = c.to
				}
			})
		}
		at := len(in) / 3 / Frames * Frames
		before, after := step(run(len(in)), at), step(run(0), at)
		turned := step(run(at), at)
		t.Logf("%s from %g to %g: %.3g, against %.3g and %.3g", c.name, c.from, c.to, turned, before, after)
		if turned > 1.1*max(before, after) {
			t.Errorf("turning %s from %g to %g makes a step of %.3g, against %.3g and %.3g", c.name, c.from, c.to, turned, before, after)
		}
	}
}
