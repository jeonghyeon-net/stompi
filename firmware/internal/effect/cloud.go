package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	registerSpace("cloud-reverb", "Cloud", "Drifting grains of your sound, half of them backwards", -1.4, newCloud,
		Parameter{Name: "size", Title: "Grain size", Unit: "ms", Min: 30, Max: 1000, Default: 450, Log: true},
		percentKnob("density", "Density", 0, 75),
		percentKnob("scatter", "Scatter", 0, 60),
		percentKnob("octaves", "Octaves", 0, 60),
		secondsKnob("decay", "Decay", 0.4, 12, 5),
		switchKnob("freeze", "Freeze", 0, "off", "on"),
		lowKnob(60), highKnob(12000, 5000), mixKnob(62))
}

// cloud is made of grains: pieces of the last seconds, each played again from
// somewhere on the stage, the longer the more of them backwards, and some an octave up or down.
// Few of them are puffs with holes between them, many melt into a long tank.
// Frozen, it takes nothing new in, and its grains play what it holds for ever.
type cloud struct {
	tape   [2]*signal.Ring
	grains [16]grainOfCloud
	wait   float32 // frames until the next grain
	place  float32 // frames ago, where the grains begin
	kept   float32 // frames for which they still begin there
	loud   float32
	held   int // frames taken in since it was frozen
	chance drift
	first  *diffuser
	tank   *tank
	near   float32 // levels of the grains themselves and of what the tank gets
	far    float32
	now    float32 // power of the fog, just now and of late
	late   float32
	even   float32
}

type grainOfCloud struct {
	at, step float32 // frames ago, and frames played a frame
	age, by  float32 // from 0 to 1, and how much of that a frame
	gain     [2]float32
	apart    float32 // frames by which the right side is later
}

const (
	cloudScatter = 3        // seconds
	cloudHold    = 1 * Rate // frames that it still takes in when frozen: the longest grain ends meanwhile
	cloudStutter = 0.2 * Rate
)

func newCloud() space {
	cloud := &cloud{chance: drift{seed: 9}, first: newDiffuser(59), tank: newTank(40, 150), even: 1}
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
	size, dense := knobs[0]/1000*Rate, knobs[1]/100
	overlap := 0.35 * hertz(5.2*dense)
	if s.kept -= frames; writing {
		s.place += frames
	}
	// a stroke is answered at once, by grains that begin with it
	loud := max(peakOf(left), peakOf(right))
	struck := writing && loud > 2*pass(frames, 1.5)*s.loud+0.004
	if struck {
		s.place, s.kept, s.wait = frames, cloudStutter, 0
	}
	s.loud = max(pass(frames, 1.5)*s.loud, loud)
	for s.wait -= frames; s.wait < 0; s.wait += max(size/overlap*(0.75+0.5*s.chance.random()), 0.03*Rate) {
		// crumbs stutter: they play one place again and again
		if s.kept <= 0 {
			s.place, s.kept = knobs[2]*knobs[2]/10000*cloudScatter*Rate*s.chance.random(), cloudStutter
		}
		s.spawn(size, knobs[3]/100, 1.9/sqrt(max(overlap, 1.4)), frozen, struck)
		struck = false
	}
	clear(left)
	clear(right)
	for i := range s.grains {
		if !writing {
			s.grains[i].at -= frames
		}
		s.grains[i].play(&s.tape, left, right, 1)
	}
	var first, second [slab]float32
	copy(first[:], left)
	copy(second[:], right)
	fog := dense * (1 - 0.6*min(0.08*Rate/size, 1)) // crumbs stay crumbs
	near, far := 1.4*(1-fog*fog), 0.05+0.95*fog*fog
	ramp(first[:len(left)], second[:len(left)], s.near, near)
	ramp(left, right, s.far, far)
	s.near, s.far = near, far
	s.first.play(left, right, 0.7, knobs[4])
	s.tank.play(left, right, tuning{size: 1, decay: knobs[4], bass: 1, damp: 7000, depth: 0.0005 * Rate, rate: 0.6, blur: 0.65})
	// a closed fog hangs still
	power := float32(1e-9)
	for i, v := range left {
		power += (v*v + right[i]*right[i]) / frames
	}
	s.now += frames / (0.05 * Rate) * (power - s.now)
	s.late += frames / (1.5 * Rate) * (power - s.late)
	even := signal.Exp2(0.35 * dense * dense * min(max(signal.Log2(s.late/s.now), -3), 3))
	ramp(left, right, s.even, even)
	s.even = even
	for i := range left {
		left[i] += first[i]
		right[i] += second[i]
	}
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
		later := float32(side) * g.apart
		tape[side].Read(piece[:len(samples)], g.at+later, to+later)
		gain := level * g.gain[side]
		for j, v := range piece[:len(samples)] {
			samples[j] += gain * (from + slope*float32(j)) * v
		}
	}
	g.at, g.age = to, g.age+g.by*frames
}

// spawn starts a grain, if one is free.
func (s *cloud) spawn(size, octaves, level float32, frozen, forward bool) {
	for i := range s.grains {
		free := &s.grains[i]
		if free.age < 1 {
			continue
		}
		*free = grainOfCloud{apart: (0.004 + 0.016*s.chance.random()) * Rate, step: 1 + 0.004*(s.chance.random()-0.5), by: 1 / size}
		if s.chance.random() < octaves {
			free.step = 2
			if s.chance.random() < 0.7 {
				free.step = 0.5
			}
		}
		if !forward && free.step < 2 && s.chance.random() < 0.3+0.6*size/Rate {
			free.step = -free.step
		}
		eats := max(free.step, 0)
		if !frozen {
			eats = max(free.step-1, 0)
		}
		free.at = 3*slab + size*eats + s.place
		place := 0.15 + 0.7*s.chance.random() // each is heard on both sides
		free.gain = [2]float32{level * sqrt(1-place), level * sqrt(place)}
		return
	}
}

func peakOf(samples []float32) (loud float32) {
	for _, v := range samples {
		loud = max(loud, v, -v)
	}
	return loud
}
