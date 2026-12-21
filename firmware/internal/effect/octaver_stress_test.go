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
	k := Find("octaver")
	var notes []float64
	for n := 0; 41.2*math.Pow(2, float64(n)/12) < 340; n++ {
		notes = append(notes, 41.2*math.Pow(2, float64(n)/12))
	}
	reversed := make([]float64, len(notes))
	jumps := make([]float64, len(notes))
	for i, hz := range notes {
		reversed[len(notes)-1-i] = hz
		jumps[i] = notes[(i*17)%len(notes)]
	}
	shuffled := slices.Clone(notes)
	rand.New(rand.NewPCG(7, 8)).Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
	orders := [][]float64{notes, reversed, jumps, shuffled}
	for _, hz := range notes {
		orders = append(orders, []float64{hz})
	}
	wrong, all := 0, 0
	for _, order := range orders {
		all += len(order)
		out := playWith(k, k.New(), guitar(float64(len(order)), order...), 120, map[string]float32{"dry": -60, "tone": 4000})
		for n, hz := range order {
			x := out[n*Rate+Rate/5 : n*Rate+Rate*4/5]
			if one, two := selfSimilarity(x, int(math.Round(Rate/hz))), selfSimilarity(x, int(math.Round(2*Rate/hz))); one > -0.5 || two < 0.8 {
				wrong++
				t.Errorf("%.1f Hz after another: like itself %.2f a period later and %.2f two later", hz, one, two)
			}
		}
	}
	t.Logf("%d of %d notes wrong", wrong, all)
}
