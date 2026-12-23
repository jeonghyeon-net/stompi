package neural_amp_modeler

import (
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
)

// The models have random weights. The references are what RTNeural, PyTorch and,
// for the older WaveNet, its definition in Python play, with the knobs halfway.
func TestForeignModels(t *testing.T) {
	for name, knobs := range map[string]int{
		"aida_x_lstm": 2, "aida_x_gru": 0, "aida_x_layers": 0, "proteus_lstm": 1, "proteus_gru": 0, "older_wavenet": 0,
	} {
		t.Run(name, func(t *testing.T) {
			model := load(t, name+".json")
			if model.Knobs() != knobs {
				t.Errorf("%d knobs, not %d", model.Knobs(), knobs)
			}
			if resampled := !strings.HasPrefix(name, "aida_x"); resampled != (model.in != nil) {
				t.Errorf("resampled %v", model.in != nil)
			}
			model.in = nil // to compare it at its own rate
			sound, want := samples(t, "chirp2048.samples"), samples(t, name+".samples")
			model.Process(sound, nil)
			peak, most := 0.0, 0.0
			for i := range want {
				peak = max(peak, math.Abs(float64(want[i])))
				most = max(most, math.Abs(float64(sound[i]-want[i])))
			}
			t.Logf("off by %.2g of a peak of %.3g", most/peak, peak)
			if !(most <= 1e-5*peak) {
				t.Errorf("off by %.2g of the peak", most/peak)
			}
		})
	}
}

// A knob moves the sound, and goes there on its way through all that is between.
func TestModelKnobs(t *testing.T) {
	for knob := range 2 {
		model := load(t, "aida_x_lstm.json")
		model.Turn(knob, 1)
		sound := make([]float32, 9600)
		model.Process(sound, nil)
		before, most := model.Rest(0), 0.0
		for _, v := range sound {
			most = max(most, math.Abs(float64(v-before)))
			before = v
		}
		if whole := math.Abs(float64(sound[len(sound)-1] - model.Rest(0))); whole < 0.01 || most > whole/4 {
			t.Errorf("knob %d moves the sound by %g, by up to %g at once", knob, whole, most)
		}
	}
}

func TestUnknownFiles(t *testing.T) {
	for _, test := range []struct{ file, want string }{
		{"", "no model that the pedal knows"},
		{"AAS1\x00\x01binary", "no model that the pedal knows"},
		{`{"name":"a snapshot"}`, "no model that the pedal knows"},
		{`{"architecture":"WaveNet"`, "broken"},
		{`{"version":"0.5.4","architecture":"WaveNet","sample_rate":"48k"}`, "the model is broken, or of a kind"},
		{`{"version":"0.8.0","architecture":"WaveNet"}`, "and this is one of 0.8.0"},
		{`{"version":"0.5.4","architecture":"LSTM","config":{"input_size":1,"hidden_size":400,"num_layers":1},"weights":[` +
			strings.Repeat("0,", 4*400*402) + `0]}`, "too big"},
		{`{"version":"0.7.0","architecture":"WaveNet","config":{"layers":[{"input_size":1,"condition_size":1,"channels":4096,` +
			`"kernel_size":1,"dilations":[1],"activation":"Tanh","groups_input":4096,"layer1x1":{"active":true,"groups":4096},"head_size":1}]},"weights":[` + strings.Repeat("0,", 30000) + `0]}`, "too big"},
	} {
		_, err := Load([]byte(test.file))
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%.40s: %v", test.file, err)
		}
	}
}

// Weights may be arrays within arrays, and the parts of a file that the core
// does without may be missing.
func TestLooseFile(t *testing.T) {
	configuration := `"architecture":"LSTM","config":{"input_size":1,"hidden_size":1,"num_layers":1},`
	want := make([]float32, 64)
	for i, file := range []string{
		`{"version":"0.5.0",` + configuration + `"weights":[1,2,3,4,5,6,7,8,0,1,0,0,0,0,1,0.5]}`,
		"\ufeff" + `{"version":"0.5.0","metadata":null,"sample_rate":null,` + configuration + `"weights":[[[1,2],[3,4],[5,6],[7,8]],[0,1,0,0],[0,0],[1],0.5]}`,
	} {
		model, err := Load([]byte(file))
		if err != nil {
			t.Fatal(err)
		}
		sound := make([]float32, 64)
		sound[3] = 0.5
		model.Process(sound, nil)
		for n := range sound {
			if i > 0 && sound[n] != want[n] {
				t.Fatalf("frame %d is %g, not %g", n, sound[n], want[n])
			}
		}
		want = sound
	}
}

func TestFit(t *testing.T) {
	data, err := os.ReadFile("testdata/slimmable.nam")
	if err != nil {
		t.Fatal(err)
	}
	for share, sizes := range map[float64]bool{0: false, 1: true} {
		model, err := Load(data)
		if err != nil {
			t.Fatal(err)
		}
		all := model.Sizes()
		if fits := model.Fit(share); fits != sizes || fits && model.Sizes() != all {
			t.Errorf("in %g of the time it fits %v, in %d of %d sizes", share, fits, model.Sizes(), all)
		}
	}
}

func BenchmarkForeignModels(b *testing.B) {
	for _, unit := range []string{"lstm", "gru"} {
		for _, hidden := range []int{16, 40, 80} {
			b.Run(fmt.Sprintf("%s/%d", unit, hidden), func(b *testing.B) {
				cells := &recurrent{inputs: 1, hidden: hidden, outputs: 1, bias: make([]float32, 4*hidden), stateBias: make([]float32, 4*hidden),
					input: func(row, _ int) float32 { return float32(math.Sin(float64(row))) },
					state: func(row, input int) float32 { return float32(math.Sin(float64(row*input))) / float32(hidden) },
					head:  func(_, input, _ int) float32 { return float32(math.Cos(float64(input))) }}
				create := newLongShortTermMemory
				if unit == "gru" {
					create = newGatedRecurrentUnit
				}
				network, err := create(cells)
				if err != nil {
					b.Fatal(err)
				}
				input := make([]float32, MaxFrames)
				for b.Loop() {
					network.run(input, 0, input, 0, len(input))
				}
				b.ReportMetric(100*float64(b.Elapsed().Nanoseconds())/float64(b.N)*Rate/MaxFrames/1e9, "%block")
			})
		}
	}
}

// What PyTorch makes of -2, -0.5, 0.7 and 8, for those that only the trainer
// knows.
func TestTrainerActivations(t *testing.T) {
	for raw, want := range map[string][4]float32{
		`"Identity"`:    {-2, -0.5, 0.7, 8},
		`"ReLU6"`:       {0, 0, 0.7, 6},
		`"Hardsigmoid"`: {0.1666667, 0.4166667, 0.6166667, 1},
		`"ELU"`:         {-0.8646647, -0.3934693, 0.7, 8},
		`"CELU"`:        {-0.8646647, -0.3934693, 0.7, 8},
		`"SELU"`:        {-1.520167, -0.6917582, 0.7354907, 8.405608},
		`"GELU"`:        {-0.04550028, -0.1542688, 0.5306254, 8},
		`"Softplus"`:    {0.126928, 0.474077, 1.103186, 8.000336},
		`"Mish"`:        {-0.2525015, -0.2207438, 0.5611483, 7.999998},
		`{"type":"Hardtanh","min_val":-0.2,"max_val":3}`: {-0.2, -0.2, 0.7, 3},
		`{"name":"Softsigmoid"}`:                         {1.0 / 6, 1.0 / 3, 0.5 + 0.35/1.7, 0.5 + 4.0/9},
	} {
		activation, err := parseActivation([]byte(raw))
		if err != nil {
			t.Error(err)
			continue
		}
		input := []float32{-2, -0.5, 0.7, 8}
		activation.apply(input, 4)
		for i, v := range input {
			if math.Abs(float64(v-want[i])) > 2e-6 {
				t.Errorf("%s makes %g, not %g", raw, input, want)
				break
			}
		}
	}
}
