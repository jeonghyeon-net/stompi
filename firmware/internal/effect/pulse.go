package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	registerSpace("pulse-reverb", "Pulse Reverb", "A tail chopped up in time, like a synthesizer", -3.4, newPulse,
		sweepRate(0.3, 16, 4),
		Parameter{Name: "sync", Title: "Sync", Choices: Notes, Max: float32(len(Notes) - 1), Default: 8},
		percentKnob("depth", "Depth", 0, 100),
		switchKnob("shape", "Shape", 1, "sine", "square", "fall", "rise"),
		secondsKnob("decay", "Decay", 0.5, 10, 4),
		percentKnob("damping", "Damping", 0, 20),
		preDelayKnob(0), lowKnob(100), highKnob(8000, 8000), mixKnob(62))
}

// pulse is a long tail that beats in time behind the clean guitar: it opens and shuts
// like the filter of a synthesizer, and but for the sine it comes and goes with it.
type pulse struct {
	first *diffuser
	tank  *tank
	phase float32
	beat  float32
	level float32
	mouth [2]signal.StateVariable
}

func newPulse() space { return &pulse{first: newDiffuser(29), tank: newTank(30, 110)} }

func (s *pulse) play(left, right, knobs []float32, context *Context) {
	s.first.play(left, right, 0.7, knobs[4])
	s.tank.play(left, right, tuning{size: 1, decay: knobs[4], bass: 1, damp: damping(knobs[5]), depth: 0.0005 * Rate, rate: 0.8, blur: 0.6})
	s.phase = cycle(s.phase, sweepTarget(knobs[0], knobs[1], context)*float32(len(left))/Rate)
	// how open and how loud it is
	var beat float32
	loud, to := true, float32(1.7)
	switch choice(knobs[3], 4) {
	case 0:
		beat, loud, to = 0.5+0.5*signal.Sine(s.phase), false, 1.45
	case 1:
		if s.phase < 0.55 {
			beat = 1
		}
	case 2:
		beat, to = (1-s.phase)*(1-s.phase), 3 // open for a moment only
	default:
		beat, to = s.phase*s.phase, 3
	}
	beat, to = 1-knobs[2]/100*(1-beat), blend(1.7, to, knobs[2]/100)
	s.beat += 0.2 * (beat - s.beat)
	if loud {
		to *= beat * beat
	}
	to = s.level + 0.2*(to-s.level)
	ramp(left, right, s.level, to)
	s.level = to
	for side, samples := range [2][]float32{left, right} {
		s.mouth[side].Tune(200*signal.Exp2(6.4*s.beat), 1.1)
		for i, v := range samples {
			samples[i], _, _ = s.mouth[side].Process(v)
		}
	}
}
