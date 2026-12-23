package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	registerSpace("spring", "Spring", "The splash and drip of an amp's springs", -2.2, newSpring,
		percentKnob("tension", "Tension", 0, 50),
		secondsKnob("decay", "Decay", 0.4, 6, 3.5),
		percentKnob("drip", "Drip", 0, 90),
		switchKnob("springs", "Springs", 1, "one", "two", "three"),
		Parameter{Name: "drive", Title: "Drive", Unit: "dB", Max: 36, Default: 8},
		lowKnob(180),
		Parameter{Name: "high", Title: "High cut", Unit: "Hz", Min: 500, Max: 5000, Default: 5000, Log: true},
		mixKnob(60))
}

// A spring is played as the sum of its modes, as in modal synthesis. A row of
// masses on springs, struck at one end and heard at the other, swings at
// frequencies that follow a sine of their number: the lows run along it fast
// and the highs crawl, which is the drip. No delay line and no allpass is in
// it. The modes run at a quarter of the rate, as a spring carries nothing
// above 5 kHz.
type spring struct {
	slowed
	modes  [3][springModes / 16]signal.Modes
	on     [3]float32 // level of each spring
	next   int        // which eight modes the knobs reach next
	knobs  [3]float32
	behind int     // eights of modes that do not follow the knobs yet
	push   float32 // gains before and behind the amplifier
	pull   float32
}

const (
	springTaps  = 48
	springModes = 208
	springRate  = Rate / 4
)

// slowed takes a sound to a quarter of the rate, where what swings below 5 kHz
// costs a quarter, and both sides of what comes of it back.
type slowed struct {
	in    [springTaps + slab]float32            // the frames that the filter spans, then new ones
	out   [2][springTaps/4 + slab/4 + 1]float32 // the same at a quarter of the rate
	phase int                                   // frames since the last one at a quarter of the rate
}

const slowedOld = springTaps / 4

// down puts samples in and returns them at a quarter of the rate, in slow.
func (s *slowed) down(slow *[slab/4 + 1]float32, samples []float32) []float32 {
	copy(s.in[springTaps:], samples)
	count := 0
	for i := range samples {
		if (s.phase+i)%4 == 0 {
			slow[count] = signal.Dot(springFilter[:], s.in[i+1:][:springTaps])
			count++
		}
	}
	copy(s.in[:], s.in[len(samples):][:springTaps])
	clear(s.out[0][slowedOld:])
	clear(s.out[1][slowedOld:])
	return slow[:count]
}

// up puts in left and right what was added to out, of so many slow frames.
func (s *slowed) up(left, right []float32, count int) {
	for side, samples := range [2][]float32{left, right} {
		out, newest := s.out[side][:], slowedOld-1
		for i := range samples {
			phase := (s.phase + i) % 4
			if phase == 0 {
				newest++
			}
			samples[i] = signal.Dot(springPhases[phase][:], out[newest-slowedOld+1:][:slowedOld])
		}
		copy(out, out[count:][:slowedOld])
	}
	s.phase = (s.phase + len(left)) % 4
}

// springFilter keeps what is below 5.5 kHz, for the change of rate.
var springFilter = func() (response [springTaps]float32) {
	var sum float32
	for i := range response {
		t := float64(i) - (springTaps-1)/2.0
		w := 2 * math.Pi * 5500 / Rate
		response[i] = float32(math.Sin(w*t) / t * (0.54 + 0.46*math.Cos(2*math.Pi*t/springTaps)))
		sum += response[i]
	}
	for i := range response {
		response[i] /= sum
	}
	return response
}()

// springPhases are its taps for each of the four frames that one at a quarter
// of the rate becomes, from the last on.
var springPhases = func() (phases [4][springTaps / 4]float32) {
	for i, v := range springFilter {
		phases[i%4][springTaps/4-1-i/4] = 4 * v
	}
	return phases
}()

func newSpring() space { return &spring{} }

// tune gives the next modes of every spring what the knobs say.
func (s *spring) tune(tension, decay, drip float32) {
	if knobs := [3]float32{tension, decay, drip}; s.knobs != knobs {
		s.knobs, s.behind = knobs, springModes/8
	}
	next := s.next
	s.next = (next + 1) % (springModes / 8)
	if s.behind == 0 {
		return
	}
	s.behind--
	top := 2600 * math.Exp2(float64(tension)/100*0.9)
	bend := (0.05 + 0.95*float64(drip)/100) * math.Pi / 2
	for i := range s.modes {
		modes := &s.modes[i][next/2]
		for j := range len(modes.Turn) / 2 {
			number := float64(8*next+j) + 1.5
			number += 0.05 * math.Sin(number*number*1.7+float64(i)) // no spring is even
			frequency := top * [3]float64{1, 0.8, 0.6}[i] * math.Sin(bend*number/(springModes+2)) / math.Sin(bend)
			fall := math.Exp(-6.9078 * (0.95 + frequency/4000) / (float64(decay) * springRate))
			sine, cosine := math.Sincos(2 * math.Pi * frequency / springRate)
			j += next % 2 * 8
			modes.Turn[j], modes.Fall[j] = float32(2*fall*cosine), float32(-fall*fall)
			// the last modes crowd together
			modes.Gain[j] = float32(sine * min(1, 6*(1-number/springModes)))
		}
	}
}

func (s *spring) play(left, right, knobs []float32, _ *Context) {
	first := s.knobs == [3]float32{}
	s.tune(knobs[0], knobs[1], knobs[2])
	for first && s.behind > 0 {
		s.tune(knobs[0], knobs[1], knobs[2])
	}
	drive := signal.Gain(knobs[4])
	// a slack spring swings farther
	slack := max(1-knobs[0]/50, 0)
	level := 0.0025 * signal.Gain(-0.75*knobs[4]-6*slack*slack)
	for i := range left {
		left[i] = level * signal.Tanh(drive*0.5*(left[i]+right[i]))
	}
	var slow [slab/4 + 1]float32
	in := s.down(&slow, left)
	for i := range s.modes {
		target := float32(0)
		if i <= choice(knobs[3], 3) {
			target = 1
		}
		if s.on[i] = towards(s.on[i], target, 0.02); s.on[i] == 0 {
			s.modes[i] = [springModes / 16]signal.Modes{}
			continue
		}
		var heard [slab/4 + 1][4]float32
		signal.Swing(s.modes[i][:], heard[:len(in)], in)
		// each side hears the far end of one spring, where neighbors swing
		// against each other, and the middle of another, where every other mode
		// stands still
		near, far := s.out[i&1][slowedOld:], s.out[1-i&1][slowedOld:]
		for j, wet := range heard[:len(in)] {
			near[j] += s.on[i] * (wet[0] - wet[1] + wet[2] - wet[3])
			far[j] += s.on[i] * math.Sqrt2 * (wet[0] - wet[2])
		}
	}
	s.up(left, right, len(in))
	// the amplifier behind the springs is driven too, and holds their tail up
	push := 1.5 * signal.Gain(0.8*knobs[4])
	pull := root(0.15*push) / push
	ramp(left, right, s.push, push)
	for i := range left {
		left[i], right[i] = signal.Tanh(left[i]), signal.Tanh(right[i])
	}
	ramp(left, right, s.pull, pull)
	s.push, s.pull = push, pull
}
