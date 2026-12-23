package neural_amp_modeler

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// The references in testdata are what NeuralAmpModelerCore makes of a chirp
// in blocks of 64 frames after its prewarm. The core_example models come with
// it, under the MIT license in testdata/LICENSE; slimmable and sequential have
// random weights and nearly every option between them.

func samples(t testing.TB, name string) []float32 {
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	input := make([]float32, len(data)/4)
	for i := range input {
		input[i] = math.Float32frombits(binary.LittleEndian.Uint32(data[4*i:]))
	}
	return input
}

func load(t testing.TB, name string) *Model {
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	model, err := Load(data)
	if err != nil {
		t.Fatal(err)
	}
	return model
}

// container wraps the A2 Lite and Full of testdata as the A2 files do.
func container(t testing.TB) []byte {
	var models []json.RawMessage
	for _, name := range []string{"a2_lite.nam", "a2_full.nam"} {
		data, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		models = append(models, data)
	}
	data, err := json.Marshal(map[string]any{"version": "0.7.0", "architecture": "SlimmableContainer", "sample_rate": 48000,
		"metadata": map[string]any{"loudness": -26}, "weights": []float32{},
		"config": map[string]any{"submodels": []map[string]any{
			{"max_value": 0.5, "model": models[0]}, {"max_value": 1, "model": models[1]}}}})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestReferences(t *testing.T) {
	for _, test := range []struct {
		model, reference string
		size             float64
		block            int
	}{
		{"a1_standard.nam", "a1_standard.samples", 1, 64},
		{"a1_nano.nam", "a1_nano.samples", 1, 64},
		{"a2_lite.nam", "a2_lite.samples", 1, 64},
		{"a2_full.nam", "a2_full.samples", 1, 64},
		{"a2_full.nam", "a2_full.samples", 1, 1},
		{"a2_full.nam", "a2_full.samples", 1, 37},
		{"a2_full.nam", "a2_full.samples", 1, 256},
		{"", "a2_container.slim0.samples", 0, 64},
		{"", "a2_container.slim1.samples", 1, 64},
		{"core_example_A2.nam", "core_example_A2.slim0.samples", 0, 64},
		{"core_example_A2.nam", "core_example_A2.slim1.samples", 1, 64},
		{"core_example_a2_feature_test.nam", "core_example_a2_feature_test.samples", 1, 64},
		{"lstm_feather.nam", "lstm_feather.samples", 1, 64},
		{"convolution.nam", "convolution.samples", 1, 64},
		{"convolution_plain.nam", "convolution_plain.samples", 1, 64},
		{"linear.nam", "linear.samples", 1, 64},
		{"core_example_condition_dsp.nam", "core_example_condition_dsp.samples", 1, 64},
		{"core_example_slimmable.nam", "core_example_slimmable.slim0.samples", 0, 64},
		{"core_example_slimmable.nam", "core_example_slimmable.slim0.5.samples", 0.5, 64},
		{"core_example_slimmable.nam", "core_example_slimmable.slim1.samples", 1, 64},
		{"slimmable.nam", "slimmable.slim0.samples", 0, 64},
		{"slimmable.nam", "slimmable.slim0.5.samples", 0.5, 64},
		{"slimmable.nam", "slimmable.slim1.samples", 1, 64},
		{"sequential.nam", "sequential.samples", 1, 64},
		{"sequential.nam", "sequential.samples", 1, 16},
	} {
		t.Run(test.reference, func(t *testing.T) {
			var model *Model
			if test.model == "" {
				var err error
				if model, err = Load(container(t)); err != nil {
					t.Fatal(err)
				}
			} else {
				model = load(t, test.model)
			}
			model.SetSize(test.size)
			input := samples(t, "chirp2048.samples")
			want := samples(t, test.reference)
			var right []float32
			if model.Outputs() == 2 {
				right = make([]float32, len(input))
			}
			for i := 0; i < len(input); i += test.block {
				end := min(i+test.block, len(input))
				if right != nil {
					model.Process(input[i:end], right[i:end])
				} else {
					model.Process(input[i:end], nil)
				}
			}
			input = append(input, right...)
			if len(input) != len(want) {
				t.Fatalf("%d frames, not %d", len(input), len(want))
			}
			peak, most := 0.0, 0.0
			for i := range want {
				peak = max(peak, math.Abs(float64(want[i])))
				most = max(most, math.Abs(float64(input[i]-want[i])))
			}
			t.Logf("off by %.2g of a peak of %.3g", most/peak, peak)
			if !(most <= 1e-5*peak) {
				t.Errorf("off by %.2g of the peak", most/peak)
			}
		})
	}
}

// a1 makes a WaveNet of the A1 shapes that the trainer had, with random
// weights.
func a1(t testing.TB, c1, c2 int, d1, d2 []int) []byte {
	count := func(in, channels, head int, dilations []int, bias bool) int {
		n := channels*in + len(dilations)*(3*channels*channels+channels+channels+channels*channels+channels) + head*channels
		if bias {
			n += head
		}
		return n
	}
	weights := make([]float32, count(1, c1, c2, d1, false)+count(c1, c2, 1, d2, true)+1)
	for i := range weights {
		weights[i] = float32(math.Sin(float64(i)*0.7)) * 0.2
	}
	layer := func(in, channels, head int, dilations []int, bias bool) map[string]any {
		return map[string]any{"input_size": in, "condition_size": 1, "channels": channels, "dilations": dilations, "activation": "Tanh",
			"head_size": head, "kernel_size": 3, "gated": false, "head_bias": bias}
	}
	data, err := json.Marshal(map[string]any{"version": "0.5.4", "architecture": "WaveNet", "sample_rate": 48000, "weights": weights,
		"config": map[string]any{"layers": []any{layer(1, c1, c2, d1, false), layer(c1, c2, 1, d2, true)}, "head": nil, "head_scale": 0.02}})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// BenchmarkModels measures the quickest blocks, against the time that they last.
func BenchmarkModels(b *testing.B) {
	files := models(b)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		for _, frames := range []int{16, 32, 64} {
			b.Run(fmt.Sprintf("%s/%d", name, frames), func(b *testing.B) {
				model, err := Load(files[name])
				if err != nil {
					b.Fatal(err)
				}
				in := samples(b, "chirp2048.samples")
				input := make([]float32, frames)
				least(b, frames, func(block int) {
					copy(input, in[block*frames%(len(in)-frames):])
					model.Process(input, nil)
				})
			})
		}
	}
}

// least reports the least share of the time of 50 blocks that their work takes, as the
// machine does other things too.
func least(b *testing.B, frames int, work func(block int)) {
	best := time.Hour
	for b.Loop() {
		start := time.Now()
		for block := range 50 {
			work(block)
		}
		best = min(best, time.Since(start))
	}
	b.ReportMetric(2*best.Seconds()*Rate/float64(frames), "%block")
}

func BenchmarkLoad(b *testing.B) {
	files := models(b)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		b.Run(name, func(b *testing.B) {
			b.SetBytes(int64(len(files[name])))
			for b.Loop() {
				if _, err := Load(files[name]); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func models(b testing.TB) map[string][]byte {
	d10 := []int{1, 2, 4, 8, 16, 32, 64, 128, 256, 512}
	d7, d13 := d10[:7], append([]int{128, 256, 512}, d10...)
	files := map[string][]byte{
		"a1-standard": a1(b, 16, 8, d10, d10),
		"a1-lite":     a1(b, 12, 6, d7, d13),
		"a1-feather":  a1(b, 8, 4, d7, d13),
		"a1-nano":     a1(b, 4, 2, d7, d13),
	}
	for _, name := range []string{"a2_full", "a2_lite", "lstm_feather", "core_example_A2"} {
		data, err := os.ReadFile(filepath.Join("testdata", name+".nam"))
		if err != nil {
			b.Fatal(err)
		}
		files[name] = data
	}
	files["a2-full-44100"] = bytes.Replace(files["a2_full"], []byte("48000"), []byte("44100"), 1)
	return files
}

// Many models play at once, so what one goes through in the caches of the
// processor counts for more than what it computes.
func TestFootprint(t *testing.T) {
	files := models(t)
	for name, most := range map[string]int{
		"a2_full": 300, "a2_lite": 110, "a1-standard": 310, "a1-lite": 210, "a1-feather": 112, "a1-nano": 60, "lstm_feather": 20,
	} {
		model, err := Load(files[name])
		if err != nil {
			t.Fatal(err)
		}
		size := 0
		switch network := model.parts[model.active].network.(type) {
		case *graph:
			size = 4 * (len(network.store.numbers) + len(network.store.weights))
			for _, product := range network.store.products {
				size += 4 * (len(product.at) + len(product.taps) + 2*len(product.shape))
			}
		case *longShortTermMemory:
			for _, layerLongShortTermMemory := range network.layers {
				size += 4 * (len(layerLongShortTermMemory.weights) + len(layerLongShortTermMemory.state) + len(layerLongShortTermMemory.products) + len(layerLongShortTermMemory.kept))
			}
		}
		t.Logf("%s: %.0f KB", name, float64(size)/1024)
		if size > most*1024 {
			t.Errorf("%s goes through %d KB, more than %d", name, size/1024, most)
		}
	}
}

// Models of the same file share their weights.
func TestShared(t *testing.T) {
	data := models(t)["a2_lite"]
	first, err := Load(data)
	if err != nil {
		t.Fatal(err)
	}
	second, _ := Load(data)
	if &first.parts[0].network.(*graph).store.weights[0] != &second.parts[0].network.(*graph).store.weights[0] {
		t.Error("the weights are there twice")
	}
}

// A model of another rate plays alike in blocks of any size, a few frames
// late, and is at rest after silence. Its gain at the lows is that of the same
// model at the rate of the pedal, as a filter of one frame has no other.
func TestRates(t *testing.T) {
	for _, rate := range []int{22050, 44100, 88200, 96000, 192000} {
		data := fmt.Appendf(nil, `{"version":"0.5.4","architecture":"ConvNet","config":{"channels":1,"dilations":[1],"batchnorm":false,"activation":"ReLU"},"weights":[0, 1, 2, 0.5, -1.5],"sample_rate":%d}`, rate)
		model, err := Load(data)
		if err != nil {
			t.Fatal(err)
		}
		// a ConvNet that does nothing but halve what is above -2
		in := make([]float32, 4800)
		for i := range in {
			in[i] = float32(0.5 * math.Sin(2*math.Pi*200*float64(i)/Rate))
		}
		var want []float32
		for _, frames := range []int{32, 16, 64, 7, 300} {
			model.Reset()
			input := slices.Clone(in)
			for n := 0; n < len(input); n += frames {
				model.Process(input[n:min(n+frames, len(input))], nil)
			}
			if want == nil {
				want = input
			}
			if !slices.Equal(input, want) {
				t.Errorf("%d Hz: blocks of %d play otherwise", rate, frames)
			}
		}
		late, sign := model.Delay()
		if late > 12 || sign != 1 {
			t.Errorf("%d Hz: %d frames late, sign %g", rate, late, sign)
		}
		peak := slices.Max(want[2400:]) - model.Rest(0)
		if math.Abs(float64(peak)-0.25) > 0.002 || math.Abs(float64(model.Rest(0))+0.5) > 1e-6 {
			t.Errorf("%d Hz: it reaches %g from a rest of %g", rate, peak, model.Rest(0))
		}
		model.Reset()
		silence := make([]float32, 480)
		model.Process(silence, nil)
		for _, v := range silence {
			if d := math.Abs(float64(v - model.Rest(0))); d > 1e-4 {
				t.Fatalf("%d Hz: silence plays %g, not %g", rate, v, model.Rest(0))
			}
		}
	}
}

func FuzzLoad(f *testing.F) {
	for _, name := range []string{"slimmable.nam", "convolution.nam", "linear.nam", "aida_x_lstm.json", "aida_x_gru.json", "aida_x_layers.json",
		"proteus_lstm.json", "proteus_gru.json", "older_wavenet.json"} {
		data, err := os.ReadFile("testdata/" + name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data[:min(len(data), 5000)])
	}
	f.Add([]byte(`{"version":"0.7.0","architecture":"LSTM","config":{"input_size":1,"hidden_size":1,"num_layers":1},"weights":[1,2,3,4,5,6,7,8,0,1,0,0,0,0,1,0.5]}`))
	f.Add([]byte(`{"version":"0.7.0","sample_rate":44100,"architecture":"WaveNet","config":{"layers":[{"input_size":1,"condition_size":1,"channels":1,` +
		`"kernel_size":2,"dilations":[1],"activation":"Tanh","head_size":1,"gating_mode":"gated","conv_pre_film":{"active":true}}]},"weights":[1,2,3,4,5,6,7,8,9,1,2,3,4,5,6,7,8]}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		start := time.Now()
		model, err := Load(data)
		if err == nil {
			var right []float32
			if model.Outputs() == 2 {
				right = make([]float32, 100)
			}
			model.Process(make([]float32, 100), right)
		}
		if took := time.Since(start); took > 5*time.Second {
			t.Errorf("it takes %v", took)
		}
	})
}
