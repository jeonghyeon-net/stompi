package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "sustainer", Title: "Sustainer", Group: "dynamics",
		About: "Squeezes and holds, for clean picking and long notes",
		New:   func() Block { return linked(&sustainer{}) },
		Parameters: []Parameter{
			percentKnob("sustain", "Sustain", 0, 75),
			{Name: "attack", Title: "Attack", Unit: "ms", Min: 5, Max: 400, Default: 15, Log: true},
			{Name: "release", Title: "Recovery", Unit: "ms", Min: 30, Max: 2000, Default: 200, Log: true},
			{Name: "tone", Title: "Tone", Unit: "dB", Min: -15, Max: 15, Default: 6},
			blendParameter,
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

func (s *sustainer) gains(gains, left, right, knobs []float32) {
	attack, release := pace(knobs[1]), pace(knobs[2])
	hold, level := pace(30), signal.Gain(knobs[5])
	for i := range gains {
		// the more it sustains, the harder it sings
		most := s.most.next(0.44 * knobs[0])
		target := most/4 - 16
		heard := ride(&s.peak, louder(left[i], right[i]), hold)
		// what is as quiet as hiss is not made louder
		cut := s.cut.next(max(heard-target+most, most*(1-awake(heard)), 0), attack, release)
		gains[i] = fromDecibels(most - cut)
		s.blends[i], s.levels[i] = s.dry.next(knobs[4]/100), s.level.next(level)
	}
}

func (s *sustainer) voice(side int, samples, gains, knobs []float32) {
	voice := &s.sides[side]
	voice.tone.aim(knobs[3], 900/2) // at twice the rate
	voice.over.Up(s.doubled[:], samples)
	for i := range samples {
		pair := s.doubled[2*i : 2*i+2]
		for j, dry := range pair {
			pair[j] = blend(signal.Tanh(voice.tone.process(dry*gains[i])), dry, s.blends[i])
		}
	}
	voice.over.Down(samples, s.doubled[:])
	for i := range samples {
		samples[i] *= s.levels[i]
	}
}
