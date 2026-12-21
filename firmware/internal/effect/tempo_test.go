package effect

import "testing"

func TestSeconds(t *testing.T) {
	c := &Context{Tempo: 120}
	for note, want := range map[string]float32{"free": 0, "1/4": 0.5, "1/8.": 0.375, "1/4t": 1.0 / 3, "1/1": 2} {
		i := -1
		for j, n := range Notes {
			if n == note {
				i = j
			}
		}
		if got := Seconds(float32(i), c); got != want {
			t.Errorf("%s at 120: %v, want %v", note, got, want)
		}
	}
}
