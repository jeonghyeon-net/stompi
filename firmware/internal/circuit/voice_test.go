package circuit

import (
	"math"
	"testing"
	"time"
)

func TestVoice(t *testing.T) {
	for _, times := range []int{4, 2} {
		moved, there := NewVoice("overdrive", times), NewVoice("overdrive", times)
		block := make([]float32, 16)
		play := func(v *Voice, seconds, place float32) float64 {
			energy, at := 0.0, 0
			for ; at < int(seconds*rate); at += len(block) {
				for i := range block {
					block[i] = float32(chord(1+float64(at+i)/rate) / Volts)
				}
				v.Process(block, place)
				for _, sample := range block {
					energy += float64(sample * sample)
				}
			}
			return math.Sqrt(energy / float64(at))
		}
		before := play(moved, .1, .1)
		if count := testing.AllocsPerRun(10, func() { play(moved, .001, .1) }); count > 0 {
			t.Errorf("%d times: %g allocations", times, count)
		}
		play(moved, .001, .9)
		for moved.busy.Load() {
			time.Sleep(time.Millisecond)
		}
		play(moved, .5, .9)
		play(there, .5, .9)
		after, want := play(moved, .1, .9), play(there, .1, .9)
		if !(math.Abs(after/want-1) < 1e-3) || after < 1.2*before {
			t.Errorf("%d times: level %.4f before the knob turned and %.4f after, but %.4f is right", times, before, after, want)
		}
	}
}
