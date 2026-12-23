package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "swell", Title: "Auto Swell", Group: "dynamics",
		About: "No pick at all: each note grows from dark silence like a bowed string",
		New:   func() Block { return linked(&swelling{}) },
		Parameters: []Parameter{
			{Name: "attack", Title: "Rise", Unit: "ms", Min: 20, Max: 3000, Default: 600, Log: true},
			percentKnob("sensitivity", "Sensitivity", 0, 70),
			{Name: "curve", Title: "Curve", Min: -100, Max: 100, Default: 20},
			percentKnob("depth", "Depth", 0, 100),
		}})
}

// swelling fades every note in, as a bow or a hand on the volume does, so that
// no pick is heard: from dark to bright, and on against the string as it dies.
// A pick is a level that rises quickly over what rang before it.
type swelling struct {
	peak, slow  float32 // the slow one in dB
	rest        int     // frames until the next pick may come
	falling     bool
	part, level float32
	ready       bool
	push        float32
	opens       [MaxFrames]float32
	split       [2]signal.OnePole
	depth       ease
	bend        ease
}

func (s *swelling) gains(gains, left, right, knobs []float32) {
	const asleep = -66
	if !s.ready {
		s.slow, s.ready = -120, true
	}
	rise := 1000 / (knobs[0] * Rate)
	jump := 17 - 0.12*knobs[1]
	bend := signal.Exp2(knobs[2] / 40)
	release, follow, fall, slow := pace(40), pace(25), pace(1), pace(60)
	var push float32
	for i := range gains {
		now := ride(&s.peak, louder(left[i], right[i]), release)
		s.slow += follow * (now - s.slow)
		s.rest--
		if s.rest < 0 && now > asleep && now > s.slow+jump {
			s.falling, s.rest = true, Rate/15
		}
		switch {
		case s.falling || now < asleep:
			s.level -= fall * s.level
			if s.level < 0.003 {
				s.falling, s.part = false, 0
			}
		default:
			s.part = min(s.part+rise, 1)
			s.level += fall * (signal.Exp2(s.bend.next(bend)*signal.Log2(s.part)) - s.level)
		}
		if i%slab == 0 {
			push = fromDecibels(min(max(0.8*(-18-now), 0), 14) * awake(now))
		}
		s.push = min(s.push+slow*(push-s.push), max(0.18/s.peak, 1)) // the next pick is not lifted
		depth := s.depth.next(knobs[3] / 100)
		gains[i] = 1 - depth*(1-s.level*s.push)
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
