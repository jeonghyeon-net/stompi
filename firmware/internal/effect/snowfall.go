package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	registerSpace("snowfall", "Snowfall", "A soft tail that breaks up into glittering flakes", -1, newSnowfall,
		percentKnob("flakes", "Flakes", 0, 80),
		Parameter{Name: "density", Title: "Density", Unit: "Hz", Min: 4, Max: 160, Default: 20, Log: true},
		Parameter{Name: "size", Title: "Flake size", Unit: "ms", Min: 12, Max: 150, Default: 50, Log: true},
		percentKnob("glitter", "Glitter", 0, 65),
		secondsKnob("decay", "Decay", 0.6, 10, 4),
		percentKnob("damping", "Damping", 0, 40),
		preDelayKnob(0), lowKnob(300), highKnob(12000, 12000), mixKnob(60))
}

// snowfall is a dark tail out of which flakes fall: moments of it, most an octave
// or two up, each somewhere else on the stage. At first they are a flurry, and as
// the tail thins out each can be heard alone.
type snowfall struct {
	first  *diffuser
	tank   *tank
	tape   [2]*signal.Ring
	flakes [16]grainOfCloud
	fold   [2][2]signal.Section // keeps out what would fold when it is played fast
	thin   [2]signal.OnePole
	soft   [2]signal.OnePole
	wait   float32
	chance drift
	loud   float32 // of the tail, falling slowly
	level  [2]float32
	dull   [2]float32
}

func newSnowfall() space {
	snow := &snowfall{first: newDiffuser(43), tank: newTank(43, 150), chance: drift{seed: 2468013}}
	for side := range snow.tape {
		snow.tape[side] = signal.NewRing(Rate)
		snow.fold[side][0].Set(signal.LowPass.At(5500, 0.54, 0))
		snow.fold[side][1].Set(signal.LowPass.At(5500, 1.31, 0))
		snow.thin[side].Tune(350)
		snow.soft[side].Tune(5000)
	}
	for i := range snow.flakes {
		snow.flakes[i].age = 1
	}
	return snow
}

func (s *snowfall) play(left, right, knobs []float32, _ *Context) {
	count := len(left)
	frames := float32(count)
	s.first.play(left, right, 0.7, knobs[4])
	s.tank.play(left, right, tuning{size: 1, decay: knobs[4], bass: 1, damp: damping(0.7 * knobs[5]), depth: 0.0006 * Rate, rate: 0.7, blur: 0.6})
	for side, samples := range [2][]float32{left, right} {
		var below [slab]float32
		copy(below[:], samples)
		signal.Filter(below[:count], &s.fold[side][0], &s.fold[side][1])
		s.tape[side].Write(below[:count])
	}
	s.loud = max(peakOf(left), peakOf(right), s.loud*pass(frames, 6))
	now := max(peakOf(left), peakOf(right))

	size := knobs[2] * Rate / 1000
	var flakes [2][slab]float32
	// fewer and fewer fall while the tail dies away
	thinner := min(now/(s.loud+1e-9), 1)
	for s.wait -= frames; s.wait < 0; s.wait += Rate / knobs[1] * (0.3 + 1.4*s.chance.random()) * (1 + 2*(1-thinner)) {
		s.fall(size, knobs[3]/100)
	}
	many := min(knobs[1]*knobs[2]/1000, 16)
	level := 3.4 * signal.Exp2(-0.4*signal.Log2(max(many, 1)))
	for i := range s.flakes {
		s.flakes[i].play(&s.tape, flakes[0][:count], flakes[1][:count], level)
	}
	most := max(1.6*s.loud, 1e-6) // where many fall on one spot
	// the tail itself is soft and dark
	part, pace := knobs[0]/100, smoothing(damping(knobs[5])/2)
	to := [2]float32{sqrt(1 - part), sqrt(part)}
	from := s.level
	for side, samples := range [2][]float32{left, right} {
		for i, v := range flakes[side][:count] {
			_, v = s.thin[side].Process(v)
			v, _ = s.soft[side].Process(v)
			flakes[side][i] = most * signal.Tanh(v/most)
		}
		dull := s.dull[side]
		for i, v := range samples {
			dull += pace * (v - dull)
			at := float32(i) / frames
			samples[i] = blend(from[0], to[0], at)*dull + blend(from[1], to[1], at)*flakes[side][i]
		}
		s.dull[side] = dull
	}
	s.level = to
}

// fall starts a flake, if one is free.
func (s *snowfall) fall(size, glitter float32) {
	for i := range s.flakes {
		flake := &s.flakes[i]
		if flake.age < 1 {
			continue
		}
		step := float32(2)
		if s.chance.random() < glitter {
			step = 4
		} else if s.chance.random() > 2*glitter {
			step = 1
		}
		place, loud := s.chance.random(), float32(1)
		if step == 4 {
			loud = 0.56
		}
		*flake = grainOfCloud{at: 2*slab + size*(step-1) + 0.12*Rate*s.chance.random(), step: step, by: 1 / size,
			gain: [2]float32{loud * sqrt(1-place), loud * sqrt(place)}}
		return
	}
}
