package effect

import (
	"math/rand/v2"
	"os"
	"slices"
	"testing"
)

// What a player feels is how late the first of a sound comes out. A kind may be
// later than soonest only if that is what it does: then byNature says how much.
const soonest = 1.0 // ms

var byNature = map[string]float64{
	"swell":       14,  // fades the pick in
	"slicer":      190, // waits for the next slice
	"warble":      9,   // the pitch can only bend around a delay
	"vibrato":     2,
	"synthesizer": 32,  // has to hear the pitch first
	"shifter":     1.5, // reads slower than it writes, so a pick takes longer to come
}

// late is how many ms after a sound a slot first makes a tenth of what it
// makes in the first 50 ms.
func late(slot *Slot, sound []float32) float64 {
	const start = Rate / 10
	slot.level = 1
	chain := &Chain{Slots: []*Slot{slot}}
	in := make([]float32, start)
	for i := range in {
		in[i] = 1e-5 * float32(i%7-3) // the converter is never silent
	}
	in = append(in, sound...)
	left, right := slices.Clone(in), slices.Clone(in)
	for at := 0; at+Frames <= len(left); at += Frames {
		chain.Process(left[at:at+Frames], right[at:at+Frames], &Context{Tempo: 120})
	}
	numbers(left)
	begin := func(samples []float32) float64 {
		most := float32(peak(samples[start : start+Rate/20]))
		for i, v := range samples {
			if v = max(v, -v); v > most/10 && v > 1e-3 {
				return float64(i) * 1000 / Rate
			}
		}
		return 1000
	}
	return begin(left) - begin(in)
}

func TestLate(t *testing.T) {
	random := rand.New(rand.NewPCG(9, 9))
	noise := make([]float32, Rate/5)
	for i := range noise {
		noise[i] = random.Float32() - 0.5
	}
	check := func(name string, limit float64, slot func() *Slot) {
		// a tone of its own may hide one of them, but not both
		now := min(late(slot(), noise), late(slot(), strum(0.2, 220)))
		if now > 0.3 {
			t.Logf("%-20s %5.2f ms", name, now)
		}
		if now > limit {
			t.Errorf("%s is %.2f ms late", name, now)
		}
	}
	for _, kind := range Kinds() {
		check(kind.Name, max(soonest, byNature[kind.Name]), func() *Slot { return NewSlot(1, kind, kind.New(), true, kind.Defaults()) })
	}
	for _, file := range []string{"a1_standard.nam", "a1_nano.nam", "core_example_A2.nam", "lstm_feather.nam", "aida_x_lstm.json", "proteus_gru.json"} {
		check(file, 0.3, func() *Slot {
			data, err := os.ReadFile("../neural-amp-modeler/testdata/" + file)
			if err != nil {
				t.Fatal(err)
			}
			kind := Find("neural-amp-modeler")
			block := kind.New()
			if err := block.(Loader).Load(file, data); err != nil {
				t.Fatal(err)
			}
			return NewSlot(1, kind, block, true, kind.Defaults())
		})
	}
	// many files begin with silence
	for _, rate := range []int{44100, 48000, 96000} {
		response := append(make([]float64, rate/20), cabinetResponse(rate, 3000, 0.1)...)
		check("impulse-response", soonest, func() *Slot {
			return NewSlot(1, Find("impulse-response"), load(t, "impulse-response", encode(response, rate, 1, 24, 1, false)), true, nil)
		})
	}
}
