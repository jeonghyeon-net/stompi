package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	registerSpace("pulse-reverb", "Pulse Reverb", "A tail that pulses in time", -4.4, newPulse,
		sweepRate(0.3, 16, 4),
		Parameter{Name: "sync", Title: "Sync", Choices: Notes, Max: float32(len(Notes) - 1), Default: 8},
		percentKnob("depth", "Depth", 0, 75),
		switchKnob("shape", "Shape", 0, "sine", "square", "fall", "rise"),
		secondsKnob("decay", "Decay", 0.5, 10, 4),
		percentKnob("damping", "Damping", 0, 20),
		preDelayKnob(0), lowKnob(120), highKnob(10000), mixKnob(35))
}

// pulse is a long tail that beats in time behind the clean guitar.
type pulse struct {
	first *diffuser
	tank  *tank
	phase float32
	level float32
}

func newPulse() space { return &pulse{first: newDiffuser(29), tank: newTank(30, 110)} }

func (s *pulse) play(left, right, knobs []float32, context *Context) {
	s.first.play(left, right, 0.7, knobs[4])
	s.tank.play(left, right, tuning{size: 1, decay: knobs[4], bass: 1, damp: damping(knobs[5]), depth: 0.0005 * Rate, rate: 0.8, blur: 0.6})
	s.phase = cycle(s.phase, sweepTarget(knobs[0], knobs[1], context)*float32(len(left))/Rate)
	var beat float32
	switch choice(knobs[3], 4) {
	case 0:
		beat = 0.5 + 0.5*signal.Sine(s.phase)
	case 1:
		if s.phase < 0.35 {
			beat = 1
		}
	case 2:
		beat = (1 - s.phase) * (1 - s.phase)
	default:
		beat = s.phase * s.phase
	}
	to := s.level + 0.35*(1.5*(1-knobs[2]/100*(1-beat))-s.level)
	ramp(left, right, s.level, to)
	s.level = to
}
