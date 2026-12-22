package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	registerSpace("cloud-reverb", "Cloud", "Grains of your sound, scattered and frozen", newCloud,
		Param{Name: "size", Title: "Grain size", Unit: "ms", Min: 30, Max: 1000, Default: 300, Log: true},
		percentKnob("density", "Density", 0, 70),
		percentKnob("scatter", "Scatter", 0, 40),
		percentKnob("octaves", "Octaves", 0, 35),
		secondsKnob("decay", "Decay", 0.4, 10, 4),
		switchKnob("freeze", "Freeze", 0, "off", "on"),
		lowKnob(150), highKnob(9000), mixKnob(55))
}

// cloud is made of grains: pieces of the last seconds, each played again from
// somewhere on the stage, some an octave up or down, that melt into a long
// tank. Frozen, it takes nothing new in, and its grains play what it holds
// for ever.
type cloud struct {
	tape   [2]*signal.Ring
	grains [12]grainOfCloud
	wait   float32 // frames until the next grain
	held   int     // frames taken in since it was frozen
	chance drift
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
	s := &cloud{chance: drift{seed: 9}, tank: newTank(40, 150)}
	for i := range s.tape {
		s.tape[i] = signal.NewRing((cloudScatter + 2) * Rate)
	}
	for i := range s.grains {
		s.grains[i].age = 1
	}
	return s
}

func (s *cloud) play(l, r, p []float32, _ *Context) {
	n := float32(len(l))
	frozen := p[5] > 0.5
	if !frozen {
		s.held = 0
	} else if s.held > 0 || max(peakOf(l), peakOf(r)) > 0.003 {
		// it waits for a sound before it holds it
		s.held += len(l)
	}
	writing := s.held < cloudHold
	if writing {
		s.tape[0].Write(l)
		s.tape[1].Write(r)
	}
	clear(l)
	clear(r)
	size := p[0] / 1000 * Rate
	overlap := 1.5 + 0.095*p[1]
	for s.wait -= n; s.wait < 0; s.wait += size / overlap {
		s.spawn(size, p[2]/100, p[3]/100, frozen)
	}
	level := 1.1 / float32(math.Sqrt(float64(overlap)/3))
	var piece [slab]float32
	for i := range s.grains {
		g := &s.grains[i]
		if g.age >= 1 {
			continue
		}
		if !writing {
			g.at -= n
		}
		to := g.at + (1-g.step)*n
		from, slope := hump(g.age), hump(min(g.age+g.by*n, 1))
		slope = (slope - from) / n
		for side, x := range [2][]float32{l, r} {
			s.tape[side].Read(piece[:len(x)], g.at, to)
			gain := level * g.gain[side]
			for j, v := range piece[:len(x)] {
				x[j] += gain * (from + slope*float32(j)) * v
			}
		}
		g.at, g.age = to, g.age+g.by*n
	}
	s.tank.play(l, r, tuning{size: 1, decay: p[4], bass: 1, damp: 7000, depth: 0.001 * Rate, rate: 0.6, blur: 0.65})
}

// spawn starts a grain, if one is free.
func (s *cloud) spawn(size, scatter, octaves float32, frozen bool) {
	for i := range s.grains {
		g := &s.grains[i]
		if g.age < 1 {
			continue
		}
		*g = grainOfCloud{step: 1 + 0.004*(s.chance.random()-0.5), by: 1 / size}
		if s.chance.random() < octaves {
			g.step = 2
			if s.chance.random() < 0.4 {
				g.step = 0.5
			}
		}
		eats := g.step
		if !frozen {
			eats = max(g.step-1, 0)
		}
		g.at = 3*slab + size*eats + (0.02+scatter*scatter*cloudScatter)*Rate*s.chance.random()
		place := s.chance.random()
		g.gain = [2]float32{float32(math.Sqrt(float64(1 - place))), float32(math.Sqrt(float64(place)))}
		return
	}
}

func peakOf(x []float32) (loud float32) {
	for _, v := range x {
		loud = max(loud, v, -v)
	}
	return loud
}
