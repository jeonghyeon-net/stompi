package effect

import (
	"bytes"
	"math"
	"math/rand/v2"
	"os"
	"testing"
)

// A2 is a real model of an amp in both sizes, which comes with
// NeuralAmpModelerCore.
func a2(t *testing.T) (*Kind, Block) {
	data, err := os.ReadFile("../neural-amp-modeler/testdata/core_example_A2.nam")
	if err != nil {
		t.Fatal(err)
	}
	k := Find("neural-amp-modeler")
	b := k.New()
	if err := b.(Loader).Load("A2.nam", data); err != nil {
		t.Fatal(err)
	}
	return k, b
}

func TestAmpWithoutModel(t *testing.T) {
	k := Find("neural-amp-modeler")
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

// withLevel returns the A2 model with more in its metadata.
func withLevel(t *testing.T, more string) Block {
	data, err := os.ReadFile("../neural-amp-modeler/testdata/core_example_A2.nam")
	if err != nil {
		t.Fatal(err)
	}
	b := Find("neural-amp-modeler").New()
	if err := b.(Loader).Load("A2.nam", bytes.Replace(data, []byte(`"input_level_dbu"`), []byte(more+`"input_level_dbu"`), 1)); err != nil {
		t.Fatal(err)
	}
	return b
}

// captured is a model with two knobs: the first turns down the sound and the
// second its highs.
const captured = `{"in_shape":[null,null,3],"layers":[{"type":"conv1d","activation":"tanh","shape":[null,null,4],
	"kernel_size":[2],"dilation":[1],"weights":[[[[0,0,-9,9],[0,0,0,0],[0,0,0,0]],[[1,-1,9,-9],[1.5,1.5,0,0],[0,0,1.5,1.5]]],[0,0,0,0]]},
	{"type":"dense","activation":"","shape":[null,null,1],"weights":[[[1],[-1],[1],[-1]],[0]]}]}`

func TestNAMKnobs(t *testing.T) {
	knobs(t, Find("neural-amp-modeler"), func(knob string) Block {
		if knob == "drive" || knob == "tone" {
			return load(t, "neural-amp-modeler", []byte(captured))
		}
		return withLevel(t, `"output_level_dbu": 12.3, `)
	}, map[string]map[string]float32{
		"full-scale": {"calibrate": 1, "normalize": 0},
	}, "size")
}

// Models of other programs play in the block like any other, and what it
// refuses leaves the sound as it is.
func TestForeignFiles(t *testing.T) {
	k, in := Find("neural-amp-modeler"), guitar(0.5, 110, 220)
	for _, name := range []string{"aida_x_lstm.json", "aida_x_gru.json", "proteus_lstm.json", "older_wavenet.json"} {
		data, err := os.ReadFile("../neural-amp-modeler/testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if out := play(load(t, "neural-amp-modeler", data), k, in, nil); rootMeanSquare(out) < 1e-4 {
			t.Errorf("%s is silent", name)
		}
	}
	refused := func(name string, data []byte) {
		b := k.New()
		err := b.(Loader).Load(name, data)
		if err == nil {
			t.Errorf("%s plays", name)
			return
		}
		t.Logf("%s: %v", name, err)
		if out := play(b, k, in, nil); math.Abs(rootMeanSquare(out)-rootMeanSquare(in)) > 1e-6 {
			t.Errorf("%s: the sound does not go through", name)
		}
	}
	refused("snapshot", []byte("\x01\x02 not a model"))
	refused("impulse.wav", []byte("RIFF\x00\x00\x00\x00WAVEfmt "))
	defer func(share float64) { busiest = share }(busiest)
	busiest = 0
	refused("slow", []byte(captured))
}

// A dry sound must meet the model's in time: half of each is no quieter than
// either would be.
func TestNAMMix(t *testing.T) {
	k, b := a2(t)
	t.Logf("%d frames late, turned %g", b.(*amp).late, b.(*amp).sign)
	in := guitar(2, 110, 220)
	at := func(mix float32) float64 {
		_, b := a2(t)
		return rootMeanSquare(play(b, k, in, func(_ int, p []float32) { p[k.index("mix")], p[k.index("input")] = mix, -24 }))
	}
	if dry, half, wet := at(0), at(50), at(100); half < 1.2*max(dry, wet) {
		t.Errorf("dry %.3f, wet %.3f, both %.3f", dry, wet, half)
	} else if d := math.Abs(dry - rootMeanSquare(in)); d > 1e-3 {
		t.Errorf("without the model it is %.3f, not %.3f", dry, rootMeanSquare(in))
	}
}

// What comes out must not depend on how the sound is cut into blocks.
func TestNAMBlocks(t *testing.T) {
	in := guitar(1, 110, 82.4)
	var want []float32
	for _, frames := range []int{32, 16, 64, 7} {
		k, b := a2(t)
		p, out := k.Defaults(), append([]float32(nil), in...)
		p[k.index("bass")], p[k.index("gate")], p[k.index("mix")] = 8, -40, 60
		for n := 0; n < len(out); n += frames {
			b.Process(out[n:min(n+frames, len(out))], p, &Context{Tempo: 120})
		}
		if want == nil {
			want = out
		}
		for i := range out {
			if d := math.Abs(float64(out[i] - want[i])); d > 1e-4 {
				t.Fatalf("in blocks of %d, frame %d is %g off", frames, i, d)
			}
		}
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
		{"bass", 4, 0, 10},
		{"mix", 10, 100, 0},
		{"tight", 9, 20, 800},
		{"normalize", 2, 1, 0},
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
