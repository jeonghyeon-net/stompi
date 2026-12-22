package effect

import (
	"encoding/binary"
	"flag"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

var null = flag.String("null", "", "a folder with what the kinds made before, to compare with; what is missing is written")

// TestNull tells whether a change made for speed changed the sound: render
// with -null before it, and again after it.
func TestNull(t *testing.T) {
	if *null == "" {
		t.Skip("needs -null")
	}
	knobs := map[string]func(Parameter, *rand.Rand) float32{
		"normal": func(parameter Parameter, _ *rand.Rand) float32 { return parameter.Default },
		"random": func(parameter Parameter, random *rand.Rand) float32 {
			return parameter.Min + random.Float32()*(parameter.Max-parameter.Min)
		},
	}
	for _, kind := range Kinds() {
		if kind.Files != "" {
			continue
		}
		for how, knob := range knobs {
			t.Run(kind.Name+"/"+how, func(t *testing.T) {
				random := rand.New(rand.NewPCG(7, 8))
				chain := &Chain{Slots: []*Slot{NewSlot(1, kind, kind.New(), true, nil)}}
				var out []float32
				for n := 0; n+Frames <= len(testSound); n += Frames {
					if n%Rate == 0 {
						for i, parameter := range kind.Parameters {
							chain.Slots[0].Set(i, knob(parameter, random))
						}
					}
					left, right := slices.Clone(testSound[n:n+Frames]), make([]float32, Frames)
					chain.Process(left, right, &Context{Tempo: 120})
					out = append(append(out, left...), right...)
				}
				name := filepath.Join(*null, kind.Name+"-"+how)
				data, err := os.ReadFile(name)
				if err != nil {
					data, _ = binary.Append(nil, binary.LittleEndian, out)
					if err := os.WriteFile(name, data, 0o644); err != nil {
						t.Fatal(err)
					}
					return
				}
				old := make([]float32, len(out))
				if _, err := binary.Decode(data, binary.LittleEndian, old); err != nil {
					t.Fatal(err)
				}
				var difference, whole float64
				for i, v := range out {
					difference += float64(v-old[i]) * float64(v-old[i])
					whole += float64(old[i]) * float64(old[i])
				}
				decibels, ear := 10*math.Log10(difference/whole+1e-20), apart(listen(old), listen(out))
				t.Logf("%.0f dB from what it was, and %.2f dB to the ear", decibels, ear)
				if decibels > -90 && ear > 0.5 {
					t.Error("that is another sound")
				}
			})
		}
	}
}
