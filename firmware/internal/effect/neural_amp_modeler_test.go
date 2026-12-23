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
func architecture2(t *testing.T) (*Kind, Block) {
	data, err := os.ReadFile("../neural-amp-modeler/testdata/core_example_A2.nam")
	if err != nil {
		t.Fatal(err)
	}
	kind := Find("neural-amp-modeler")
	block := kind.New()
	if err := block.(Loader).Load("A2.nam", data); err != nil {
		t.Fatal(err)
	}
	return kind, block
}

func TestAmplifierWithoutModel(t *testing.T) {
	kind := Find("neural-amp-modeler")
	in := guitar(0.5, 110)
	out := play(kind.New(), kind, in, nil)
	for i := range in {
		if out[i] != in[i] {
			t.Fatalf("without a model it changes frame %d", i)
		}
	}
	if err := kind.New().(Loader).Load("bad.nam", []byte(`{"version":"0.5.4","architecture":"WaveNet","sample_rate":44100}`)); err == nil {
		t.Error("it loads a model without weights")
	}
}

func TestAmplifier(t *testing.T) {
	kind, block := architecture2(t)
	in := guitar(4, 82.4, 110, 146.8, 196, 246.9, 329.6)
	random := rand.New(rand.NewPCG(5, 6))
	out := play(block, kind, in, func(frame int, knobs []float32) {
		if frame%(Rate/20) < Frames {
			for i, parameter := range kind.Parameters {
				knobs[i] = parameter.Min + random.Float32()*(parameter.Max-parameter.Min)
			}
		}
	})
	if p := peak(out); p > 64 || p < 0.01 {
		t.Errorf("with knobs turned at random it reaches %.2f", p)
	}
	knobs := kind.Defaults()
	samples := make([]float32, Frames)
	context := &Context{Tempo: 120}
	if n := testing.AllocsPerRun(100, func() {
		copy(samples, in)
		block.Process(samples, knobs, context)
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
	block := Find("neural-amp-modeler").New()
	if err := block.(Loader).Load("A2.nam", bytes.Replace(data, []byte(`"input_level_dbu"`), []byte(more+`"input_level_dbu"`), 1)); err != nil {
		t.Fatal(err)
	}
	return block
}

// captured is a model with two knobs: the first turns down the sound and the
// second its highs.
const captured = `{"in_shape":[null,null,3],"layers":[{"type":"conv1d","activation":"tanh","shape":[null,null,4],
	"kernel_size":[2],"dilation":[1],"weights":[[[[0,0,-9,9],[0,0,0,0],[0,0,0,0]],[[1,-1,9,-9],[1.5,1.5,0,0],[0,0,1.5,1.5]]],[0,0,0,0]]},
	{"type":"dense","activation":"","shape":[null,null,1],"weights":[[[1],[-1],[1],[-1]],[0]]}]}`

func TestNeuralAmpModelerKnobs(t *testing.T) {
	knobs(t, Find("neural-amp-modeler"), func(knob string) Block {
		if knob == "drive" || knob == "tone" {
			return load(t, "neural-amp-modeler", []byte(captured))
		}
		return withLevel(t, `"output_level_dbu": 12.3, `)
	}, map[string]map[string]float32{
		"full-scale": {"normalize": 0},
		"normalize":  {"calibrate": 0}, // calibrated, this model happens to be as loud as a guitar
	}, "size")
}

// Models of other programs play in the block like any other, and what it
// refuses leaves the sound as it is.
func TestForeignFiles(t *testing.T) {
	kind, in := Find("neural-amp-modeler"), guitar(0.5, 110, 220)
	for _, name := range []string{"aida_x_lstm.json", "aida_x_gru.json", "proteus_lstm.json", "older_wavenet.json"} {
		data, err := os.ReadFile("../neural-amp-modeler/testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if out := play(load(t, "neural-amp-modeler", data), kind, in, nil); rootMeanSquare(out) < 1e-4 {
			t.Errorf("%s is silent", name)
		}
	}
	refused := func(name string, data []byte) {
		block := kind.New()
		err := block.(Loader).Load(name, data)
		if err == nil {
			t.Errorf("%s plays", name)
			return
		}
		t.Logf("%s: %v", name, err)
		if out := play(block, kind, in, nil); math.Abs(rootMeanSquare(out)-rootMeanSquare(in)) > 1e-6 {
			t.Errorf("%s: the sound does not go through", name)
		}
	}
	refused("snapshot", []byte("\x01\x02 not a model"))
	refused("impulse.wav", []byte("RIFF\x00\x00\x00\x00WAVEfmt "))
	refused("loud", []byte(`{"version":"0.5.4","architecture":"Linear","config":{"receptive_field":1,"bias":false},"weights":[1e30]}`))
	defer func(share float64) { busiest = share }(busiest)
	busiest = 0
	refused("slow", []byte(captured))
}

// A dry sound must meet the model's in time: half of each is a little louder than
// either would be, and no more than 2 dB.
func TestNeuralAmpModelerMix(t *testing.T) {
	kind, block := architecture2(t)
	t.Logf("%d frames late, turned %g", block.(*neuralAmpModeler).late, block.(*neuralAmpModeler).sign)
	in := guitar(2, 110, 220)
	at := func(mix float32) float64 {
		_, block := architecture2(t)
		return rootMeanSquare(play(block, kind, in, func(_ int, knobs []float32) {
			knobs[kind.index("mix")], knobs[kind.index("input")], knobs[kind.index("level")] = mix, -13, 7
		}))
	}
	if dry, half, wet := at(0), at(50), at(100); half < 1.1*max(dry, wet) || half > 1.26*max(dry, wet) {
		t.Errorf("dry %.3f, wet %.3f, both %.3f", dry, wet, half)
	} else if d := math.Abs(dry - rootMeanSquare(in)); d > 1e-3 {
		t.Errorf("without the model it is %.3f, not %.3f", dry, rootMeanSquare(in))
	}
}

// What comes out must not depend on how the sound is cut into blocks.
func TestNeuralAmpModelerBlocks(t *testing.T) {
	in := guitar(1, 110, 82.4)
	var want []float32
	for _, frames := range []int{32, 16, 64, 7} {
		kind, block := architecture2(t)
		knobs, out := kind.Defaults(), append([]float32(nil), in...)
		knobs[kind.index("bass")], knobs[kind.index("gate")], knobs[kind.index("mix")] = 8, -40, 60
		for n := 0; n < len(out); n += frames {
			block.Process(out[n:min(n+frames, len(out))], knobs, &Context{Tempo: 120})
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

// A model must get as many dBu as the amp did when it was captured, and as from a usual
// audio interface when its file does not say how many those were: too hot a guitar is
// all that every capture sounds like.
func TestNeuralAmpModelerLevel(t *testing.T) {
	kind, in := Find("neural-amp-modeler"), guitar(1, 110, 220)
	for file, level := range map[string]float32{"core_example_A2.nam": 14.76, "a1_nano.nam": 12} {
		data, err := os.ReadFile("../neural-amp-modeler/testdata/" + file)
		if err != nil {
			t.Fatal(err)
		}
		got := playWith(kind, load(t, "neural-amp-modeler", data), in, 120, map[string]float32{"normalize": 0})
		want := playWith(kind, load(t, "neural-amp-modeler", data), in, 120, map[string]float32{"normalize": 0, "calibrate": 0, "input": 1.15 - level})
		for i := range got {
			if math.Abs(float64(got[i]-want[i])) > 1e-4 {
				t.Fatalf("%s: frame %d is %g, not %g", file, i, got[i], want[i])
			}
		}
	}
}

// step is the largest change from a frame to the next in the 100 ms from
// frame at.
func step(samples []float32, at int) (most float64) {
	for i := at; i < at+Rate/10; i++ {
		most = max(most, math.Abs(float64(samples[i]-samples[i-1])))
	}
	return most
}

// Turning the size or the input must not click: the steps from a frame to
// the next, just after the turn, stay as they are there with the knob where
// it starts or where it ends.
func TestAmplifierDoesNotClick(t *testing.T) {
	in := guitar(1, 110, 82.4)
	for _, test := range []struct {
		name      string
		parameter int
		from, to  float32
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
			kind, block := architecture2(t)
			return play(block, kind, in, func(frame int, knobs []float32) {
				knobs[test.parameter] = test.from
				if frame >= at {
					knobs[test.parameter] = test.to
				}
			})
		}
		at := len(in) / 3 / Frames * Frames
		before, after := step(run(len(in)), at), step(run(0), at)
		turned := step(run(at), at)
		t.Logf("%s from %g to %g: %.3g, against %.3g and %.3g", test.name, test.from, test.to, turned, before, after)
		if turned > 1.1*max(before, after) {
			t.Errorf("turning %s from %g to %g makes a step of %.3g, against %.3g and %.3g", test.name, test.from, test.to, turned, before, after)
		}
	}
}

// The gate closes on what is below it, down to nothing, and turned off it lets all of it through.
func TestNeuralAmpModelerGate(t *testing.T) {
	hiss := guitar(1, 110)
	for i := range hiss {
		hiss[i] *= 0.002
	}
	at := func(gate float32) float64 {
		kind, block := architecture2(t)
		return rootMeanSquare(play(block, kind, hiss, with(kind, map[string]float32{"gate": gate, "mix": 100})))
	}
	if off, closed := at(-70), at(-20); off < 1e-5 || closed > 0.01*off {
		t.Errorf("of %.6f the gate leaves %.6f, and turned off %.6f", rootMeanSquare(hiss), closed, off)
	}
}
