package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	registerSpace("reverse-reverb", "Reverse Reverb", "Swells up backwards into each note", -5.4, newReverseReverb,
		secondsKnob("time", "Time", 0.15, 2, 0.9),
		sweepSync,
		Parameter{Name: "rise", Title: "Rise", Unit: "dB", Min: 3, Max: 60, Default: 26},
		percentKnob("diffusion", "Diffusion", 0, 70),
		Parameter{Name: "feedback", Title: "Repeats", Unit: "%", Max: 90, Default: 0},
		lowKnob(100), highKnob(12000, 12000), mixKnob(60))
}

// reverseReverb is a tail played backwards: a crowd of echoes that swells after
// each note and breaks off at its loudest.
type reverseReverb struct {
	first  *diffuser
	echoes *crowd
	last   *diffuser
}

func newReverseReverb() space {
	return &reverseReverb{newDiffuser(13), newCrowd(24, 2), newDiffuser(37)}
}

func (s *reverseReverb) play(left, right, knobs []float32, context *Context) {
	seconds := knobs[0]
	if note := Seconds(knobs[1], context); note > 0 {
		for seconds = note; seconds > 2; {
			seconds /= 2
		}
	}
	s.echoes.turn(seconds * Rate)
	s.first.play(left, right, 0.009*knobs[3], 14)
	s.echoes.write(left, right, again(knobs[4]/90, seconds*Rate, 14))
	// the steeper it is, the fewer echoes make up the sound
	swell, loud := rising(knobs[2]), 1.3*float32(math.Sqrt(float64(0.2+knobs[2]/40)))
	// barely smeared, they come in six throbs
	s.echoes.play(left, right, func(at float32) float32 {
		throb := max(1.6*signal.Sine(6*at-0.25), 0)
		return loud * swell(at) * blend(throb, 1, min(knobs[3]/60, 1))
	})
	s.last.play(left, right, 0.0085*knobs[3], 14)
}
