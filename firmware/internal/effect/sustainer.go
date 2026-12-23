package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "sustainer", Title: "Sustainer", Group: "dynamics",
		About: "Every note sings at one level until the string stops",
		New:   func() Block { return linked(&sustainer{}) },
		Parameters: []Parameter{
			percentKnob("sustain", "Sustain", 0, 80),
			{Name: "attack", Title: "Attack", Unit: "ms", Min: 10, Max: 600, Default: 15, Log: true},
			{Name: "release", Title: "Recovery", Unit: "ms", Min: 30, Max: 5000, Default: 200, Log: true},
			{Name: "tone", Title: "Tone", Unit: "dB", Min: -6, Max: 6, Default: 1.5},
			blendParameter,
			{Name: "level", Title: "Level", Unit: "dB", Min: -24, Max: 12, Default: 0},
		}})
}

// sustainer brings every note to the same level and holds it there while the
// string dies, up to a gain that the sustain sets: a pedal's squash. It
// pushes the middle of the guitar forward and sings through a soft bend, as a bow does. The slower
// the attack, the longer a pick stands out before it.
type sustainer struct {
	peak                   float32
	cut                    detector
	most, dry, level, even ease
	blends, levels, evens  [MaxFrames]float32
	push                   ease
	pushes                 [MaxFrames]float32
	doubled                [2 * MaxFrames]float32
	pump                   pump
	player                 player
	sides                  [2]struct {
		over signal.Twice
		tone tilter
		nose signal.StateVariable
	}
}

func (s *sustainer) gains(gains, left, right, knobs []float32) {
	attack, release := pace(knobs[1]), pace(knobs[2])
	hold, short, late := pace(min(30, knobs[2]/10)), pace(30), signal.Log2(knobs[1]/10)
	// as loud however much it sustains
	level, even := signal.Gain(knobs[5]), signal.Gain(6.2+knobs[0]*(0.00204*knobs[0]-0.476))
	push := 0.3 + 3*knobs[0]*knobs[0]/10000
	breath := 3.2 * max(signal.Log2(knobs[2]/200), 0) // a slow one ducks after a pick
	for i := range gains {
		s.pushes[i] = s.push.next(push)
		// the more it sustains, the harder it sings
		most := s.most.next(0.44 * knobs[0])
		target := most/8 - 11
		heard := ride(&s.peak, louder(left[i], right[i]), hold)
		cut := s.cut.next(max(heard-target+most, 0), attack, release)
		gains[i] = fromDecibels(most - cut)
		s.blends[i] = 1 - (1-s.dry.next(knobs[4]/100))*s.player.next(left[i], right[i])
		open, pressed := s.pump.next(left[i], right[i], short, release)
		s.levels[i], s.evens[i] = s.level.next(level), s.even.next(even)*fromDecibels(2.4*late*open-breath*pressed*(1-open))
	}
}

func (s *sustainer) voice(side int, samples, gains, knobs []float32) {
	voice := &s.sides[side]
	voice.tone.aim(knobs[3], 500/2) // at twice the rate
	voice.nose.Tune(850/2, 0.7)
	voice.over.Up(s.doubled[:], samples)
	for i := range samples {
		pair := s.doubled[2*i : 2*i+2]
		for j, dry := range pair {
			note := voice.tone.process(dry*gains[i]) * s.pushes[i]
			_, nose, _ := voice.nose.Process(note)
			pair[j] = blend(roof(signal.Tanh(note+3*nose)*s.evens[i]), dry, s.blends[i])
		}
	}
	voice.over.Down(samples, s.doubled[:])
	for i := range samples {
		samples[i] *= s.levels[i]
	}
}
