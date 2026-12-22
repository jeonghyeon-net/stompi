package effect

import "math"

func init() {
	registerSpace("reverse-reverb", "Reverse Reverb", "Swells up backwards into each note", newReverseReverb,
		secondsKnob("time", "Time", 0.15, 2, 0.8),
		sweepSync,
		Param{Name: "rise", Title: "Rise", Unit: "dB", Min: 3, Max: 60, Default: 26},
		percentKnob("diffusion", "Diffusion", 0, 60),
		Param{Name: "feedback", Title: "Repeats", Unit: "%", Max: 90, Default: 0},
		lowKnob(120), highKnob(9000), mixKnob(60))
}

// reverseReverb is a tail played backwards: a crowd of echoes that swells after
// each note and breaks off at its loudest.
type reverseReverb struct {
	echoes *crowd
	last   *diffuser
}

func newReverseReverb() space { return &reverseReverb{newCrowd(16, 2), newDiffuser(43)} }

func (s *reverseReverb) play(l, r, p []float32, c *Context) {
	seconds := p[0]
	if note := Seconds(p[1], c); note > 0 {
		for seconds = note; seconds > 2; {
			seconds /= 2
		}
	}
	s.echoes.turn(seconds * Rate)
	s.echoes.write(l, r, min(p[4]/100, pass(seconds*Rate, 14)))
	// the steeper it is, the fewer echoes make up the sound
	swell, loud := rising(p[2]), 1.3*float32(math.Sqrt(float64(0.2+p[2]/40)))
	s.echoes.play(l, r, func(at float32) float32 { return loud * swell(at) })
	s.last.play(l, r, 0.0085*p[3])
}
