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
	knobs := map[string]func(Param, *rand.Rand) float32{
		"normal": func(p Param, _ *rand.Rand) float32 { return p.Default },
		"random": func(p Param, random *rand.Rand) float32 { return p.Min + random.Float32()*(p.Max-p.Min) },
	}
	for _, k := range Kinds() {
		if k.Files != "" {
			continue
		}
		for how, knob := range knobs {
			t.Run(k.Name+"/"+how, func(t *testing.T) {
				random := rand.New(rand.NewPCG(7, 8))
				chain := &Chain{Slots: []*Slot{NewSlot(1, k, k.New(), true, nil)}}
				var out []float32
				for n := 0; n+Frames <= len(testSound); n += Frames {
					if n%Rate == 0 {
						for i, p := range k.Params {
							chain.Slots[0].Set(i, knob(p, random))
						}
					}
					l, right := slices.Clone(testSound[n:n+Frames]), make([]float32, Frames)
					chain.Process(l, right, &Context{Tempo: 120})
					out = append(append(out, l...), right...)
				}
				name := filepath.Join(*null, k.Name+"-"+how)
				data, err := os.ReadFile(name)
				if err != nil {
					data, _ = binary.Append(nil, binary.LittleEndian, out)
					if err := os.WriteFile(name, data, 0o644); err != nil {
						t.Fatal(err)
					}
					return
				}
				var apart, whole float64
				for i, v := range out {
					was := math.Float32frombits(binary.LittleEndian.Uint32(data[4*i:]))
					apart += float64(v-was) * float64(v-was)
					whole += float64(was) * float64(was)
				}
				if decibels := 10 * math.Log10(apart/whole+1e-20); decibels > -90 {
					t.Errorf("%.0f dB from what it was", decibels)
				} else {
					t.Logf("%.0f dB from what it was", decibels)
				}
			})
		}
	}
}
