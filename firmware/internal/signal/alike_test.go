package signal

import (
	"math/rand/v2"
	"testing"
)

func hiss(frames int) []float32 {
	return noise(rand.New(rand.NewPCG(1, uint64(frames))), frames, 1e9)
}

func same(first, second float32) bool {
	return max(first-second, second-first) <= 1e-5*max(first, -first, 1)
}

func TestCorrelate(t *testing.T) {
	sound, past := hiss(88), hiss(500)
	for _, step := range []int{1, 4} {
		var products, squares [Lags]float32
		Correlate(&products, &squares, sound, past, step)
		for lag := range Lags {
			var product, square float32
			for i, v := range sound {
				old := past[i*step+lag]
				product += v * old
				square += old * old
			}
			if !same(products[lag], product) || !same(squares[lag], square) {
				t.Errorf("step %d, lag %d: %v and %v, not %v and %v", step, lag, products[lag], squares[lag], product, square)
			}
		}
	}
}

func TestDiffer(t *testing.T) {
	for frames := 4; frames <= 40; frames += 4 {
		first, second := hiss(frames), hiss(frames + 1)[1:]
		var want float32
		for i := range first {
			want += (first[i] - second[i]) * (first[i] - second[i])
		}
		if got := Differ(first, second); !same(got, want) {
			t.Errorf("%d frames: %v, not %v", frames, got, want)
		}
	}
}
