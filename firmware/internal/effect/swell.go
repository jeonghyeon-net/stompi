package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "swell", Title: "Auto Swell", Group: "dynamics",
		About: "Fades each note in, like a volume pedal",
		New:   func() Block { return linked(&swelling{}) },
		Params: []Param{
			{Name: "attack", Title: "Rise", Unit: "ms", Min: 20, Max: 3000, Default: 350, Log: true},
			percentKnob("sensitivity", "Sensitivity", 0, 70),
			{Name: "curve", Title: "Curve", Min: -100, Max: 100, Default: 20},
			percentKnob("depth", "Depth", 0, 100),
		}})
}

// swelling fades every note in, as a bow or a hand on the volume does, so that
// no pick is heard. A pick is a level that rises quickly over what rang
// before it.
type swelling struct {
	peak, slow float32 // the slow one in dB
	rest       int     // frames until the next pick may come
	falling    bool
	t, level   float32
	ready      bool
	depth      ease
	bend       ease
}

func (s *swelling) gains(g, l, r, p []float32) {
	const asleep = -66
	if !s.ready {
		s.slow, s.ready = -120, true
	}
	rise := 1000 / (p[0] * Rate)
	jump := 20 - 0.17*p[1]
	bend := signal.Exp2(p[2] / 40)
	release, follow, fall := pace(40), pace(25), pace(2)
	for i := range g {
		now := ride(&s.peak, louder(l[i], r[i]), release)
		s.slow += follow * (now - s.slow)
		s.rest--
		if s.rest < 0 && now > asleep && now > s.slow+jump {
			s.falling, s.rest = true, Rate/15
		}
		switch {
		case s.falling || now < asleep:
			s.level -= fall * s.level
			if s.level < 0.003 {
				s.falling, s.t = false, 0
			}
		default:
			s.t = min(s.t+rise, 1)
			s.level += fall * (signal.Exp2(s.bend.next(bend)*signal.Log2(s.t)) - s.level)
		}
		g[i] = 1 - s.depth.next(p[3]/100)*(1-s.level)
	}
}
