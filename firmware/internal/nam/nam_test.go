package nam

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// The references in testdata are what NeuralAmpModelerCore makes of a chirp
// in blocks of 64 frames after its prewarm. The core_example models come with
// it, under the MIT license in testdata/LICENSE.

func samples(t testing.TB, name string) []float32 {
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	x := make([]float32, len(b)/4)
	for i := range x {
		x[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return x
}

func load(t testing.TB, name string) *Model {
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	m, err := Load(b)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// container wraps the A2 Lite and Full of testdata as the A2 files do.
func container(t testing.TB) []byte {
	var models []json.RawMessage
	for _, name := range []string{"a2_lite.nam", "a2_full.nam"} {
		b, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		models = append(models, b)
	}
	b, err := json.Marshal(map[string]any{"version": "0.7.0", "architecture": "SlimmableContainer", "sample_rate": 48000,
		"metadata": map[string]any{"loudness": -26}, "weights": []float32{},
		"config": map[string]any{"submodels": []map[string]any{
			{"max_value": 0.5, "model": models[0]}, {"max_value": 1, "model": models[1]}}}})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestReferences(t *testing.T) {
	for _, c := range []struct {
		model, reference string
		size             float64
		block            int
	}{
		{"a1_standard.nam", "a1_standard.f32", 1, 64},
		{"a1_nano.nam", "a1_nano.f32", 1, 64},
		{"a2_lite.nam", "a2_lite.f32", 1, 64},
		{"a2_full.nam", "a2_full.f32", 1, 64},
		{"a2_full.nam", "a2_full.f32", 1, 1},
		{"a2_full.nam", "a2_full.f32", 1, 37},
		{"a2_full.nam", "a2_full.f32", 1, 256},
		{"", "a2_container.slim0.f32", 0, 64},
		{"", "a2_container.slim1.f32", 1, 64},
		{"core_example_A2.nam", "core_example_A2.slim0.f32", 0, 64},
		{"core_example_A2.nam", "core_example_A2.slim1.f32", 1, 64},
		{"core_example_a2_feature_test.nam", "core_example_a2_feature_test.f32", 1, 64},
		{"lstm_feather.nam", "lstm_feather.f32", 1, 64},
		{"convolution.nam", "convolution.f32", 1, 64},
		{"convolution_plain.nam", "convolution_plain.f32", 1, 64},
		{"linear.nam", "linear.f32", 1, 64},
	} {
		t.Run(c.reference, func(t *testing.T) {
			var m *Model
			if c.model == "" {
				var err error
				if m, err = Load(container(t)); err != nil {
					t.Fatal(err)
				}
			} else {
				m = load(t, c.model)
			}
			m.SetSize(c.size)
			x := samples(t, "chirp2048.f32")
			want := samples(t, c.reference)
			for i := 0; i < len(x); i += c.block {
				m.Process(x[i:min(i+c.block, len(x))])
			}
			peak, most := 0.0, 0.0
			for i := range want {
				peak = max(peak, math.Abs(float64(want[i])))
				most = max(most, math.Abs(float64(x[i]-want[i])))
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
	count := func(in, c, head int, d []int, bias bool) int {
		n := c*in + len(d)*(3*c*c+c+c+c*c+c) + head*c
		if bias {
			n += head
		}
		return n
	}
	w := make([]float32, count(1, c1, c2, d1, false)+count(c1, c2, 1, d2, true)+1)
	for i := range w {
		w[i] = float32(math.Sin(float64(i)*0.7)) * 0.2
	}
	layer := func(in, c, head int, d []int, bias bool) map[string]any {
		return map[string]any{"input_size": in, "condition_size": 1, "channels": c, "dilations": d, "activation": "Tanh",
			"head_size": head, "kernel_size": 3, "gated": false, "head_bias": bias}
	}
	b, err := json.Marshal(map[string]any{"version": "0.5.4", "architecture": "WaveNet", "sample_rate": 48000, "weights": w,
		"config": map[string]any{"layers": []any{layer(1, c1, c2, d1, false), layer(c1, c2, 1, d2, true)}, "head": nil, "head_scale": 0.02}})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// BenchmarkModels measures a block of 64 frames, against the 1333 µs it lasts.
func BenchmarkModels(b *testing.B) {
	d10 := []int{1, 2, 4, 8, 16, 32, 64, 128, 256, 512}
	d7, d13 := d10[:7], append([]int{128, 256, 512}, d10...)
	files := map[string]func() []byte{
		"a1-standard": func() []byte { return a1(b, 16, 8, d10, d10) },
		"a1-lite":     func() []byte { return a1(b, 12, 6, d7, d13) },
		"a1-feather":  func() []byte { return a1(b, 8, 4, d7, d13) },
		"a1-nano":     func() []byte { return a1(b, 4, 2, d7, d13) },
	}
	for _, name := range []string{"a2_full", "a2_lite", "lstm_feather"} {
		files[name] = func() []byte {
			data, err := os.ReadFile(filepath.Join("testdata", name+".nam"))
			if err != nil {
				b.Fatal(err)
			}
			return data
		}
	}
	for _, name := range []string{"a1-standard", "a1-lite", "a1-feather", "a1-nano", "a2_full", "a2_lite", "lstm_feather"} {
		b.Run(name, func(b *testing.B) {
			m, err := Load(files[name]())
			if err != nil {
				b.Fatal(err)
			}
			in := samples(b, "chirp2048.f32")
			x := make([]float32, 64)
			b.ResetTimer()
			for i := range b.N {
				copy(x, in[(i*64)%(len(in)-64):])
				m.Process(x)
			}
			b.ReportMetric(100*b.Elapsed().Seconds()/float64(b.N)/1333e-6, "%block")
		})
	}
}
