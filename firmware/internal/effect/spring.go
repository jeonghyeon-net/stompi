package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/dsp"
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
	in    [springTaps + slab]float32            // the frames that the filter spans, then new ones
	out   [2][springTaps/4 + slab/4 + 1]float32 // the same at a quarter of the rate
	phase int                                   // frames since the last one at a quarter of the rate
	modes [3][springModes / 8]eightModes
	on    [3]float32 // level of each spring
	next  int        // which modes the knobs reach next
	tuned bool
}

const (
	springTaps  = 48
	springModes = 208
	springRate  = Rate / 4
)

// eightModes are swings, each kept as its last two frames.
type eightModes struct {
	now, was         [8]float32
	turn, fall, gain [8]float32
}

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

func newSpring() space { return &spring{} }

// tune gives the next modes of every spring what the knobs say.
func (s *spring) tune(tension, decay, drip float32) {
	top := 2600 * math.Exp2(float64(tension)/100*0.9)
	bend := (0.05 + 0.95*float64(drip)/100) * math.Pi / 2
	for i := range s.modes {
		m := &s.modes[i][s.next]
		for j := range m.now {
			n := float64(8*s.next+j) + 1.5
			n += 0.05 * math.Sin(n*n*1.7+float64(i)) // no spring is even
			hz := top * [3]float64{1, 0.8, 0.6}[i] * math.Sin(bend*n/(springModes+2)) / math.Sin(bend)
			fall := math.Exp(-6.9078 * (0.95 + hz/4000) / (float64(decay) * springRate))
			sin, cos := math.Sincos(2 * math.Pi * hz / springRate)
			m.turn[j], m.fall[j] = float32(2*fall*cos), float32(-fall*fall)
			// the last modes crowd together
			m.gain[j] = float32(sin * min(1, 6*(1-n/springModes)))
		}
	}
	s.next = (s.next + 1) % (springModes / 8)
}

// play adds the swings, struck by in, to what is heard at the far end, where
// neighbours swing against each other, and in the middle of the spring, where
// every other one stands still.
func (m *eightModes) play(in, end, middle []float32) {
	a0, a1, a2, a3, a4, a5, a6, a7 := m.now[0], m.now[1], m.now[2], m.now[3], m.now[4], m.now[5], m.now[6], m.now[7]
	b0, b1, b2, b3, b4, b5, b6, b7 := m.was[0], m.was[1], m.was[2], m.was[3], m.was[4], m.was[5], m.was[6], m.was[7]
	end, middle = end[:len(in)], middle[:len(in)]
	for i, x := range in {
		b0, a0 = a0, x*m.gain[0]+m.turn[0]*a0+m.fall[0]*b0
		b1, a1 = a1, x*m.gain[1]+m.turn[1]*a1+m.fall[1]*b1
		b2, a2 = a2, x*m.gain[2]+m.turn[2]*a2+m.fall[2]*b2
		b3, a3 = a3, x*m.gain[3]+m.turn[3]*a3+m.fall[3]*b3
		b4, a4 = a4, x*m.gain[4]+m.turn[4]*a4+m.fall[4]*b4
		b5, a5 = a5, x*m.gain[5]+m.turn[5]*a5+m.fall[5]*b5
		b6, a6 = a6, x*m.gain[6]+m.turn[6]*a6+m.fall[6]*b6
		b7, a7 = a7, x*m.gain[7]+m.turn[7]*a7+m.fall[7]*b7
		even, odd := (a0+a2)+(a4+a6), (a1+a3)+(a5+a7)
		end[i] += even - odd
		middle[i] += (a0 - a2) + (a4 - a6)
	}
	m.now = [8]float32{a0, a1, a2, a3, a4, a5, a6, a7}
	m.was = [8]float32{b0, b1, b2, b3, b4, b5, b6, b7}
}

func (s *spring) play(l, r, p []float32, _ *Context) {
	s.tune(p[0], p[1], p[2])
	for !s.tuned {
		s.tune(p[0], p[1], p[2])
		s.tuned = s.next == 0
	}
	drive := dsp.DB(p[4])
	level := 0.0025 / float32(math.Sqrt(float64(drive)))
	var in [slab/4 + 1]float32
	n := 0
	for i := range l {
		s.in[springTaps+i] = level * dsp.Tanh(drive*0.5*(l[i]+r[i]))
		if (s.phase+i)%4 == 0 {
			var sum float32
			for j, v := range s.in[i+1 : i+1+springTaps] {
				sum += springFilter[j] * v
			}
			in[n] = sum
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
			s.modes[i] = [springModes / 8]eightModes{}
			continue
		}
		var end, middle [slab/4 + 1]float32
		for j := range s.modes[i] {
			s.modes[i][j].play(in[:n], end[:n], middle[:n])
		}
		// each side hears one end of one spring and the middle of another
		near, far := s.out[i&1][old:], s.out[1-i&1][old:]
		for j := range n {
			near[j] += s.on[i] * end[j]
			far[j] += s.on[i] * math.Sqrt2 * middle[j]
		}
	}
	for side, x := range [2][]float32{l, r} {
		out, newest := s.out[side][:], old-1
		for i := range x {
			phase := (s.phase + i) % 4
			if phase == 0 {
				newest++
			}
			var sum float32
			for k := range old {
				sum += springFilter[4*k+phase] * out[newest-k]
			}
			x[i] = 4 * sum
		}
		copy(out, out[n:][:old])
	}
	s.phase = (s.phase + len(l)) % 4
}
