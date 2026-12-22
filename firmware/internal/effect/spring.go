package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	registerSpace("spring", "Spring", "The splash and drip of an amp's springs", newSpring,
		percentKnob("tension", "Tension", 0, 50),
		secondsKnob("decay", "Decay", 0.4, 6, 2.5),
		percentKnob("drip", "Drip", 0, 85),
		switchKnob("springs", "Springs", 1, "one", "two", "three"),
		Param{Name: "drive", Title: "Drive", Unit: "dB", Max: 30, Default: 6},
		lowKnob(150),
		Param{Name: "high", Title: "High cut", Unit: "Hz", Min: 500, Max: 6000, Default: 4500, Log: true},
		mixKnob(45))
}

// A spring is played as the sum of its modes, as in modal synthesis. A row of
// masses on springs, struck at one end and heard at the other, swings at
// frequencies that follow a sine of their number: the lows run along it fast
// and the highs crawl, which is the drip. No delay line and no allpass is in
// it. The modes run at a quarter of the rate, as a spring carries nothing
// above 5 kHz.
type spring struct {
	in     [springTaps + slab]float32            // the frames that the filter spans, then new ones
	out    [2][springTaps/4 + slab/4 + 1]float32 // the same at a quarter of the rate
	phase  int                                   // frames since the last one at a quarter of the rate
	modes  [3][springModes / 16]signal.Modes
	on     [3]float32 // level of each spring
	next   int        // which eight modes the knobs reach next
	knobs  [3]float32
	behind int // eights of modes that do not follow the knobs yet
}

const (
	springTaps  = 48
	springModes = 208
	springRate  = Rate / 4
)

// springFilter keeps what is below 5.5 kHz, for the change of rate.
var springFilter = func() (h [springTaps]float32) {
	var sum float32
	for i := range h {
		t := float64(i) - (springTaps-1)/2.0
		w := 2 * math.Pi * 5500 / Rate
		h[i] = float32(math.Sin(w*t) / t * (0.54 + 0.46*math.Cos(2*math.Pi*t/springTaps)))
		sum += h[i]
	}
	for i := range h {
		h[i] /= sum
	}
	return h
}()

// springPhases are its taps for each of the four frames that one at a quarter
// of the rate becomes, from the last on.
var springPhases = func() (h [4][springTaps / 4]float32) {
	for i, v := range springFilter {
		h[i%4][springTaps/4-1-i/4] = 4 * v
	}
	return h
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
		m := &s.modes[i][next/2]
		for j := range len(m.Turn) / 2 {
			n := float64(8*next+j) + 1.5
			n += 0.05 * math.Sin(n*n*1.7+float64(i)) // no spring is even
			hz := top * [3]float64{1, 0.8, 0.6}[i] * math.Sin(bend*n/(springModes+2)) / math.Sin(bend)
			fall := math.Exp(-6.9078 * (0.95 + hz/4000) / (float64(decay) * springRate))
			sin, cos := math.Sincos(2 * math.Pi * hz / springRate)
			j += next % 2 * 8
			m.Turn[j], m.Fall[j] = float32(2*fall*cos), float32(-fall*fall)
			// the last modes crowd together
			m.Gain[j] = float32(sin * min(1, 6*(1-n/springModes)))
		}
	}
}

func (s *spring) play(l, r, p []float32, _ *Context) {
	first := s.knobs == [3]float32{}
	s.tune(p[0], p[1], p[2])
	for first && s.behind > 0 {
		s.tune(p[0], p[1], p[2])
	}
	drive := signal.Gain(p[4])
	level := 0.0025 / float32(math.Sqrt(float64(drive)))
	var in [slab/4 + 1]float32
	n := 0
	for i := range l {
		s.in[springTaps+i] = level * signal.Tanh(drive*0.5*(l[i]+r[i]))
		if (s.phase+i)%4 == 0 {
			in[n] = signal.Dot(springFilter[:], s.in[i+1:][:springTaps])
			n++
		}
	}
	copy(s.in[:], s.in[len(l):][:springTaps])

	const old = springTaps / 4
	clear(s.out[0][old:])
	clear(s.out[1][old:])
	for i := range s.modes {
		target := float32(0)
		if i <= choice(p[3], 3) {
			target = 1
		}
		if s.on[i] = towards(s.on[i], target, 0.02); s.on[i] == 0 {
			s.modes[i] = [springModes / 16]signal.Modes{}
			continue
		}
		var heard [slab/4 + 1][4]float32
		signal.Swing(s.modes[i][:], heard[:n], in[:n])
		// each side hears the far end of one spring, where neighbours swing
		// against each other, and the middle of another, where every other mode
		// stands still
		near, far := s.out[i&1][old:], s.out[1-i&1][old:]
		for j, h := range heard[:n] {
			near[j] += s.on[i] * (h[0] - h[1] + h[2] - h[3])
			far[j] += s.on[i] * math.Sqrt2 * (h[0] - h[2])
		}
	}
	for side, x := range [2][]float32{l, r} {
		out, newest := s.out[side][:], old-1
		for i := range x {
			phase := (s.phase + i) % 4
			if phase == 0 {
				newest++
			}
			x[i] = signal.Dot(springPhases[phase][:], out[newest-old+1:][:old])
		}
		copy(out, out[n:][:old])
	}
	s.phase = (s.phase + len(l)) % 4
}
