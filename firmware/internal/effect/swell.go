package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "swell", Title: "Auto Swell", Group: "dynamics",
		About: "No pick at all: each note grows from dark silence like a bowed string",
		New:   func() Block { return linked(&swelling{}) },
		Parameters: []Parameter{
			{Name: "attack", Title: "Rise", Unit: "ms", Min: 20, Max: 3000, Default: 450, Log: true},
			percentKnob("sensitivity", "Sensitivity", 0, 80),
			{Name: "curve", Title: "Curve", Min: -100, Max: 100, Default: 20},
			percentKnob("depth", "Depth", 0, 100),
		}})
}

// swelling fades every note in, as a bow or a hand on the volume does, so that
// no pick is heard: from dark to bright, and on against the string as it dies.
// Until a pick is known as one, nothing may rise far over what rang before it.
type swelling struct {
	strikes    strikes
	player     player
	peak, held float32
	falling    bool
	part, open float32
	level      float32
	push, gain float32
	guard      float32
	opens      [MaxFrames]float32
	split      [2]signal.OnePole
	depth      ease
	bend       ease
}

func (s *swelling) gains(gains, left, right, knobs []float32) {
	asleep := fromDecibels(-66)
	rise := 1000 / (knobs[0] * Rate)
	deaf := 1 - knobs[1]/100
	jump := 6.5 + deaf*(2.25+36.25*deaf)
	bend := signal.Exp2(knobs[2] / 40)
	release, follow, fall, slow, guarded := pace(40), pace(12), pace(0.8), pace(60), pace(1.5)
	var push float32
	for i := range gains {
		s.peak = max(louder(left[i], right[i]), s.peak-release*s.peak)
		s.held += follow * (s.peak - s.held)
		if s.strikes.next(left[i], right[i], jump) && s.level > 0.05 {
			s.falling = true
		}
		switch {
		case s.falling || s.peak < asleep:
			s.level -= fall * s.level
			if s.level < 0.003 {
				s.falling, s.part, s.open = false, 0, 0
			}
		default:
			s.part = min(s.part+rise, 1)
			if bend := s.bend.next(bend); i%glance == 0 {
				s.open = signal.Exp2(bend * signal.Log2(s.part))
			}
			s.level += fall * (s.open - s.level)
		}
		if i%slab == 0 {
			push = fromDecibels(min(max(0.8*(-18-decibels(s.peak)), 0), 14) * s.player.share)
		}
		s.player.next(left[i], right[i])
		s.push += slow * (push - s.push)
		depth := s.depth.next(knobs[3] / 100)
		guard := min(1, 1.8*s.held/(s.peak+1e-6))
		if guard > 0.6 { // strings that beat, not a pick
			guard = s.guard + guarded*(guard-s.guard)
		}
		s.guard = guard
		s.gain += fall * (s.level*s.push - s.gain)
		gains[i] = 1 - depth*(1-s.gain*s.guard)
		s.opens[i] = 1 - depth*(1-s.level*s.level)
	}
}

func (s *swelling) voice(side int, samples, gains, _ []float32) {
	split := &s.split[side]
	split.Tune(500)
	for i := range samples {
		low, high := split.Process(samples[i])
		samples[i] = gains[i] * (low + s.opens[i]*high)
	}
}
