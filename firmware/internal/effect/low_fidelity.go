package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	registerSpace("low-fidelity-reverb", "Low-Fidelity Reverb", "Grainy and dark, as from an old chip", newLofiReverb,
		Param{Name: "clock", Title: "Clock", Unit: "Hz", Min: 2500, Max: 24000, Default: 9000, Log: true},
		percentKnob("crush", "Crush", 0, 40),
		secondsKnob("decay", "Decay", 0.3, 8, 2.5),
		Param{Name: "drive", Title: "Drive", Unit: "dB", Max: 36, Default: 12},
		percentKnob("warble", "Warble", 0, 35),
		lowKnob(150),
		Param{Name: "high", Title: "High cut", Unit: "Hz", Min: 400, Max: 8000, Default: 4500, Log: true},
		mixKnob(50))
}

// lofiReverb is an early digital reverb with a clock of its own: slowed down, its
// room grows, its sound gets dark and its pitch bends on the way. It keeps few
// bits of each frame, counted from the loudness of the tail, so that the
// grain fades with the sound.
type lofiReverb struct {
	filter    [2]signal.StateVariable
	lines     [4]lofiLine
	smears    [2][2]lofiLine
	dull      [4]float32
	phase     float32 // of the clock
	was, is   [2]float32
	loud      float32
	slow, mid float32
	swirl     swirl
}

// lofiLine is a line of a fixed length, in ticks of the clock.
type lofiLine struct {
	past []float32
	at   int
}

func (l *lofiLine) last() float32 { return l.past[l.at] }

func (l *lofiLine) put(x float32) {
	l.past[l.at] = x
	if l.at++; l.at == len(l.past) {
		l.at = 0
	}
}

var lofiLengths = [4]int{431, 523, 673, 811}

func newLofiReverb() space {
	s := &lofiReverb{}
	for i, n := range lofiLengths {
		s.lines[i].past = make([]float32, n)
	}
	for i, n := range [4]int{113, 127, 229, 251} {
		s.smears[i%2][i/2].past = make([]float32, n)
	}
	return s
}

func (s *lofiReverb) play(l, r, p []float32, _ *Context) {
	n := float32(len(l))
	s.slow, s.mid = cycle(s.slow, 0.55*n/Rate), cycle(s.mid, 4.7*n/Rate)
	bend := p[4] * p[4] / 10000 * (0.08*signal.Sine(s.slow) + 0.02*signal.Sine(s.mid))
	clock := p[0] * (1 + bend)
	for i := range s.filter {
		s.filter[i].Tune(0.4*clock, 0.707)
	}
	drive := signal.Gain(p[3])
	out := 1.3 / float32(math.Sqrt(float64(drive)))
	var gain [4]float32
	for i, n := range lofiLengths {
		gain[i] = 0.5 * pass(float32(n)*Rate/p[0], p[2])
	}
	// the loudness falls as the knob has it, whatever the tail does, so that
	// no tail stays stuck on a step
	s.loud *= pass(n, p[2])
	grain := max(signal.Exp2(0.04*p[1]-4.5)*s.loud, 1e-8)
	fine := 1 / grain
	for i := range l {
		a, _, _ := s.filter[0].Process(l[i])
		b, _, _ := s.filter[1].Process(r[i])
		if s.phase += clock / Rate; s.phase >= 1 {
			s.phase--
			s.was = s.is
			in := [2]float32{signal.Tanh(drive * a), signal.Tanh(drive * b)}
			for side := range in {
				s.loud = max(s.loud, in[side], -in[side])
				for j := range s.smears[side] {
					line := &s.smears[side][j]
					old := line.last()
					v := in[side] - 0.6*old
					line.put(v)
					in[side] = old + 0.6*v
				}
			}
			w, x, y, z := s.lines[0].last(), s.lines[1].last(), s.lines[2].last(), s.lines[3].last()
			s.is = [2]float32{out * (w - z), out * (x + y)}
			for j, v := range [4]float32{w + x + y + z, w - x + y - z, w + x - y - z, w - x - y + z} {
				s.dull[j] += 0.75 * (v - s.dull[j])
				v = gain[j]*s.dull[j] + 0.5*in[j&1]
				s.lines[j].put(float32(int32(v*fine+float32(math.Copysign(0.5, float64(v))))) * grain)
			}
		}
		l[i] = s.was[0] + s.phase*(s.is[0]-s.was[0])
		r[i] = s.was[1] + s.phase*(s.is[1]-s.was[1])
	}
	s.swirl.play(l, r, p[4]*p[4]/10000, 1.1)
}
