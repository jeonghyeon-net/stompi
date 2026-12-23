package effect

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// Every semitone of a bass and of the low strings of a guitar, alone and one
// after another in three orders: the octave below must lock on each.
func TestOctaverEverySemitone(t *testing.T) {
	kind := Find("octaver")
	var notes []float64
	for n := 0; 41.2*math.Pow(2, float64(n)/12) < 340; n++ {
		notes = append(notes, 41.2*math.Pow(2, float64(n)/12))
	}
	reversed := make([]float64, len(notes))
	jumps := make([]float64, len(notes))
	for first, frequency := range notes {
		reversed[len(notes)-1-first] = frequency
		jumps[first] = notes[(first*17)%len(notes)]
	}
	shuffled := slices.Clone(notes)
	rand.New(rand.NewPCG(7, 8)).Shuffle(len(shuffled), func(index, second int) { shuffled[index], shuffled[second] = shuffled[second], shuffled[index] })
	orders := [][]float64{notes, reversed, jumps, shuffled}
	for _, frequency := range notes {
		orders = append(orders, []float64{frequency})
	}
	wrong, all := 0, 0
	for _, order := range orders {
		all += len(order)
		out := playWith(kind, kind.New(), guitar(float64(len(order)), order...), 120, map[string]float32{"dry": -60, "down2": -60, "tone": 4000})
		for n, frequency := range order {
			samples := out[n*Rate+Rate/5 : n*Rate+Rate*4/5]
			if one, two := selfSimilarity(samples, int(math.Round(Rate/frequency))), selfSimilarity(samples, int(math.Round(2*Rate/frequency))); one > -0.5 || two < 0.8 {
				wrong++
				t.Errorf("%.1f Hz after another: like itself %.2f a period later and %.2f two later", frequency, one, two)
			}
		}
	}
	t.Logf("%d of %d notes wrong", wrong, all)
}
