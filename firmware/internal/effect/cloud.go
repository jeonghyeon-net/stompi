package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	registerSpace("cloud-reverb", "Cloud", "Drifting grains of your sound, half of them backwards", -2.2, newCloud,
		Parameter{Name: "size", Title: "Grain size", Unit: "ms", Min: 30, Max: 1000, Default: 450, Log: true},
		percentKnob("density", "Density", 0, 70),
		percentKnob("scatter", "Scatter", 0, 60),
		percentKnob("octaves", "Octaves", 0, 60),
		secondsKnob("decay", "Decay", 0.4, 12, 5),
		switchKnob("freeze", "Freeze", 0, "off", "on"),
		lowKnob(60), highKnob(12000, 5000), mixKnob(58))
}

// cloud is made of grains: pieces of the last seconds, each played again from
// somewhere on the stage, half of them backwards and some an octave up or down, that melt into a long
// tank. Frozen, it takes nothing new in, and its grains play what it holds
// for ever.
type cloud struct {
	tape   [2]*signal.Ring
	grains [12]grainOfCloud
	wait   float32 // frames until the next grain
	held   int     // frames taken in since it was frozen
	chance drift
	first  *diffuser
	tank   *tank
}

type grainOfCloud struct {
	at, step float32 // frames ago, and frames played a frame
	age, by  float32 // from 0 to 1, and how much of that a frame
	gain     [2]float32
}

const (
	cloudScatter = 3        // seconds
	cloudHold    = 1 * Rate // frames that it still takes in when frozen: the longest grain ends meanwhile
)

func newCloud() space {
	cloud := &cloud{chance: drift{seed: 9}, first: newDiffuser(59), tank: newTank(40, 150)}
	for i := range cloud.tape {
		cloud.tape[i] = signal.NewRing((cloudScatter + 2) * Rate)
	}
	for i := range cloud.grains {
		cloud.grains[i].age = 1
	}
	return cloud
}

// color is dark and heavy, as before rain.
func (s *cloud) color() [2]signal.Curve {
	return [2]signal.Curve{signal.LowShelf.At(300, 0.7, 5), signal.HighShelf.At(1800, 0.7, -5)}
}

func (s *cloud) play(left, right, knobs []float32, _ *Context) {
	frames := float32(len(left))
	frozen := knobs[5] > 0.5
	if !frozen {
		s.held = 0
	} else if s.held > 0 || max(peakOf(left), peakOf(right)) > 0.003 {
		// it waits for a sound before it holds it
		s.held += len(left)
	}
	writing := s.held < cloudHold
	if writing {
		s.tape[0].Write(left)
		s.tape[1].Write(right)
	}
	clear(left)
	clear(right)
	size := knobs[0] / 1000 * Rate
	overlap := 1.5 + 0.095*knobs[1]
	for s.wait -= frames; s.wait < 0; s.wait += size / overlap {
		s.spawn(size, knobs[2]/100, knobs[3]/100, frozen)
	}
	level := 1.1 / float32(math.Sqrt(float64(overlap)/3))
	for i := range s.grains {
		if !writing {
			s.grains[i].at -= frames
		}
		s.grains[i].play(&s.tape, left, right, level)
	}
	s.first.play(left, right, 0.7, knobs[4])
	s.tank.play(left, right, tuning{size: 1, decay: knobs[4], bass: 1, damp: 7000, depth: 0.0005 * Rate, rate: 0.6, blur: 0.65})
}

// play adds the next frames of a grain to left and right, unless it is over.
func (g *grainOfCloud) play(tape *[2]*signal.Ring, left, right []float32, level float32) {
	if g.age >= 1 {
		return
	}
	var piece [slab]float32
	frames := float32(len(left))
	to := g.at + (1-g.step)*frames
	from, slope := hump(g.age), hump(min(g.age+g.by*frames, 1))
	slope = (slope - from) / frames
	for side, samples := range [2][]float32{left, right} {
		tape[side].Read(piece[:len(samples)], g.at, to)
		gain := level * g.gain[side]
		for j, v := range piece[:len(samples)] {
			samples[j] += gain * (from + slope*float32(j)) * v
		}
	}
	g.at, g.age = to, g.age+g.by*frames
}

// spawn starts a grain, if one is free.
func (s *cloud) spawn(size, scatter, octaves float32, frozen bool) {
	for i := range s.grains {
		free := &s.grains[i]
		if free.age < 1 {
			continue
		}
		*free = grainOfCloud{step: 1 + 0.004*(s.chance.random()-0.5), by: 1 / size}
		if s.chance.random() < octaves {
			free.step = 2
			if s.chance.random() < 0.7 {
				free.step = 0.5
			}
		}
		if free.step < 2 && s.chance.random() < 0.5 {
			free.step = -free.step
		}
		eats := max(free.step, 0)
		if !frozen {
			eats = max(free.step-1, 0)
		}
		free.at = 3*slab + size*eats + (0.02+scatter*scatter*cloudScatter)*Rate*s.chance.random()
		place := s.chance.random()
		free.gain = [2]float32{float32(math.Sqrt(float64(1 - place))), float32(math.Sqrt(float64(place)))}
		return
	}
}

func peakOf(samples []float32) (loud float32) {
	for _, v := range samples {
		loud = max(loud, v, -v)
	}
	return loud
}
