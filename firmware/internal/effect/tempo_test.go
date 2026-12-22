package effect

import "testing"

func TestSeconds(t *testing.T) {
	context := &Context{Tempo: 120}
	for note, want := range map[string]float32{"free": 0, "1/4": 0.5, "1/8.": 0.375, "1/4t": 1.0 / 3, "1/1": 2} {
		index := -1
		for j, n := range Notes {
			if n == note {
				index = j
			}
		}
		if got := Seconds(float32(index), context); got != want {
			t.Errorf("%s at 120: %v, want %v", note, got, want)
		}
	}
}
