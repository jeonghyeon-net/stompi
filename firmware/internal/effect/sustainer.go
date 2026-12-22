package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "sustainer", Title: "Sustainer", Group: "dynamics",
		About: "Squeezes and holds, for clean picking and long notes",
		New:   func() Block { return linked(&sustainer{}) },
		Params: []Param{
			percentKnob("sustain", "Sustain", 0, 75),
			{Name: "attack", Title: "Attack", Unit: "ms", Min: 5, Max: 400, Default: 15, Log: true},
			{Name: "release", Title: "Recovery", Unit: "ms", Min: 30, Max: 2000, Default: 200, Log: true},
			{Name: "tone", Title: "Tone", Unit: "dB", Min: -15, Max: 15, Default: 6},
			blendParam,
			{Name: "level", Title: "Level", Unit: "dB", Min: -24, Max: 12, Default: -6},
		}})
}

// sustainer brings every note to the same level and holds it there while the
// string dies, up to a gain that the sustain sets: a pedal's squash. The
// pick that gets through bends softly.
type sustainer struct {
	peak             float32
	cut              detector
	most, dry, level ease
	blends, levels   [MaxFrames]float32
	doubled          [2 * MaxFrames]float32
	sides            [2]struct {
		over signal.Twice
		tone tilter
	}
}

func (s *sustainer) gains(g, l, r, p []float32) {
	attack, release := pace(p[1]), pace(p[2])
	hold, level := pace(30), signal.Gain(p[5])
	for i := range g {
		// the more it sustains, the harder it sings
		most := s.most.next(0.44 * p[0])
		target := most/4 - 16
		heard := ride(&s.peak, louder(l[i], r[i]), hold)
		// what is as quiet as hiss is not made louder
		cut := s.cut.next(max(heard-target+most, most*(1-awake(heard)), 0), attack, release)
		g[i] = fromDecibels(most - cut)
		s.blends[i], s.levels[i] = s.dry.next(p[4]/100), s.level.next(level)
	}
}

func (s *sustainer) voice(side int, x, g, p []float32) {
	v := &s.sides[side]
	v.tone.aim(p[3], 900/2) // at twice the rate
	v.over.Up(s.doubled[:], x)
	for i := range x {
		pair := s.doubled[2*i : 2*i+2]
		for j, dry := range pair {
			pair[j] = blend(signal.Tanh(v.tone.process(dry*g[i])), dry, s.blends[i])
		}
	}
	v.over.Down(x, s.doubled[:])
	for i := range x {
		x[i] *= s.levels[i]
	}
}
