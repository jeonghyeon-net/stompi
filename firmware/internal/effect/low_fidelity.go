package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	registerSpace("low-fidelity-reverb", "Low-Fidelity Reverb", "Grainy and dark, as from an old chip", 1.2, newLowFidelityReverb,
		Parameter{Name: "clock", Title: "Clock", Unit: "Hz", Min: 2500, Max: 24000, Default: 6000, Log: true},
		percentKnob("crush", "Crush", 0, 60),
		secondsKnob("decay", "Decay", 0.2, 12, 2.5),
		Parameter{Name: "drive", Title: "Drive", Unit: "dB", Max: 50, Default: 28},
		percentKnob("warble", "Warble", 0, 55),
		lowKnob(420),
		Parameter{Name: "high", Title: "High cut", Unit: "Hz", Min: 400, Max: 8000, Default: 2600, Log: true},
		mixKnob(62))
}

// lowFidelityReverb is an early digital reverb with a clock of its own: slowed
// down, its room grows, its sound gets dark and its pitch bends on the way. It
// keeps few bits of each frame, counted from how loud its lines are just then,
// so that the grain fades with the sound.
type lowFidelityReverb struct {
	filter       [2]signal.StateVariable
	thin         [2]signal.OnePole // before the drive
	lines        [4]lowFidelityLine
	smears       [2][2]lowFidelityLine
	turns        [4]lowFidelityLine // smears in the loop
	dull         [4]float32
	phase        float32 // of the clock
	was, is      [2]float32
	loud, near   float32 // the most the tail may be, and what the lines hold
	slow, middle float32
	cone         [2]signal.StateVariable // of its small, cheap speaker
	bark         float32
	even         *steadier
}

func (s *lowFidelityReverb) steadied() *steadier { return s.even }

// lowFidelityLine is a line of a fixed length, in ticks of the clock.
type lowFidelityLine struct {
	past []float32
	at   int
}

func (l *lowFidelityLine) last() float32 { return l.past[l.at] }

// smear is an allpass of Schroeder around the line.
func (l *lowFidelityLine) smear(sample, gain float32) float32 {
	old := l.last()
	sample -= gain * old
	l.put(sample)
	return old + gain*sample
}

func (l *lowFidelityLine) put(sample float32) {
	l.past[l.at] = sample
	if l.at++; l.at == len(l.past) {
		l.at = 0
	}
}

var (
	lowFidelityLengths = [4]int{431, 523, 673, 811}
	lowFidelityTurns   = [4]int{163, 137, 103, 79}
)

func newLowFidelityReverb() space {
	lowFidelityReverb := &lowFidelityReverb{even: newSteadier(0, 1.1)}
	for i, n := range lowFidelityLengths {
		lowFidelityReverb.lines[i].past = make([]float32, n)
		lowFidelityReverb.turns[i].past = make([]float32, lowFidelityTurns[i])
	}
	for i, n := range [4]int{113, 127, 229, 251} {
		lowFidelityReverb.smears[i%2][i/2].past = make([]float32, n)
	}
	return lowFidelityReverb
}

func (s *lowFidelityReverb) play(left, right, knobs []float32, _ *Context) {
	frames := float32(len(left))
	s.slow, s.middle = cycle(s.slow, 0.55*frames/Rate), cycle(s.middle, 4.7*frames/Rate)
	bend := knobs[4] * knobs[4] / 10000 * (0.14*signal.Sine(s.slow) + 0.03*signal.Sine(s.middle))
	clock := knobs[0] * (1 + bend)
	for i := range s.filter {
		s.filter[i].Tune(0.4*clock, 0.707)
		s.thin[i].Tune(20 + 24*knobs[3])
	}
	drive := signal.Gain(knobs[3])
	level := root(0.15*drive) / drive
	var gain [4]float32
	for i, n := range lowFidelityLengths {
		gain[i] = 0.5 * pass(float32(n+lowFidelityTurns[i])*Rate/knobs[0], knobs[2])
	}
	out := 1.3 * evened(2*gain[1]) * signal.Gain(4.5-0.225*knobs[3]) // as the speaker makes it louder
	// the loudness falls as the knob has it, whatever the tail does, so that
	// no tail stays stuck on a step
	s.loud *= pass(frames, knobs[2])
	coarse, fall := signal.Exp2(0.5*sqrt(knobs[1])-5), pass(Rate/clock, 0.3)
	burst := max(0.0024*knobs[3]*knobs[3], 0.01)
	whole := 0.5 / signal.Tanh(0.5*burst)
	bark := signal.Gain(0.32*knobs[3]) - 1
	more := (bark - s.bark) / frames
	for i := range s.cone {
		s.cone[i].Tune(1200*signal.Exp2(0.02*(knobs[3]-28)), 1)
	}
	for i := range left {
		tone, _, _ := s.filter[0].Process(left[i])
		b, _, _ := s.filter[1].Process(right[i])
		// the harder it is driven, the more the small amplifier in it barks
		_, tone = s.thin[0].Process(tone)
		_, b = s.thin[1].Process(b)
		if s.phase += clock / Rate; s.phase >= 1 {
			s.phase--
			s.was = s.is
			in := [2]float32{level * signal.Tanh(drive*tone), level * signal.Tanh(drive*b)}
			for side := range in {
				s.loud = max(s.loud, in[side], -in[side])
				for j := range s.smears[side] {
					in[side] = s.smears[side][j].smear(in[side], 0.6)
				}
			}
			w, x, y, z := s.lines[0].last(), s.lines[1].last(), s.lines[2].last(), s.lines[3].last()
			next := [4]float32{w + x + y + z, w - x + y - z, w + x - y - z, w - x - y + z}
			s.near *= fall
			for j, v := range next {
				s.dull[j] += 0.75 * (v - s.dull[j])
				v = s.turns[j].smear(gain[j]*s.dull[j]+0.5*in[j&1], 0.5)
				next[j], s.near = v, max(s.near, v, -v)
			}
			// its little speaker breaks up too, as much for a soft tail
			loud := max(s.near, 1e-8)
			for side, v := range [2]float32{w - z, x + y} {
				s.is[side] = out * whole * loud * signal.Tanh(burst*v/loud)
			}
			grain := max(coarse*min(s.near, s.loud), 1e-8)
			for j, v := range next {
				s.lines[j].put(float32(int32(v/grain+float32(math.Copysign(0.5, float64(v))))) * grain)
			}
		}
		left[i] = s.was[0] + s.phase*(s.is[0]-s.was[0])
		right[i] = s.was[1] + s.phase*(s.is[1]-s.was[1])
		_, tone, _ = s.cone[0].Process(left[i])
		_, b, _ = s.cone[1].Process(right[i])
		s.bark += more
		left[i] += s.bark * tone
		right[i] += s.bark * b
	}
}
