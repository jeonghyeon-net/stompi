package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "sequencer", Title: "Step Filter", Group: "filter",
		About: "Steps a filter through a pattern in time",
		New:   func() Block { return newSequencer() },
		Parameters: []Parameter{
			switchKnob("pattern", "Pattern", 2, "rise", "fall", "groove", "leaps", "random"),
			{Name: "steps", Title: "Steps", Min: 2, Max: 16, Default: 8},
			sweepRate(0.5, 20, 6),
			{Name: "sync", Title: "Sync", Choices: Notes, Max: float32(len(Notes) - 1), Default: 8},
			switchKnob("type", "Type", 0, filterTypes...),
			frequencyKnob("low", "Low", 80, 1000, 200),
			frequencyKnob("high", "High", 500, 8000, 3500),
			resonanceKnob("resonance", "Resonance", 16, 6),
			percentKnob("smooth", "Smooth", 0, 10),
			percentKnob("gate", "Gate", 0, 0),
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// The steps of the patterns that are not a slope, from 0, low, to 1, high.
var (
	groove = [16]float32{0.7, 0.2, 1, 0, 0.45, 0.9, 0.1, 0.6, 0.8, 0, 1, 0.3, 0.55, 0.05, 0.75, 0.35}
	leaps  = [16]float32{0, 1, 0, 0.8, 0.1, 0.65, 0.2, 0.5, 0.3, 0.5, 0.2, 0.65, 0.1, 0.8, 0, 1}
)

// sequencer steps a filter through a pattern in time. Random holds a new
// place at every step, but keeps most of the last round, so that there is a
// line to it that slowly turns into another.
type sequencer struct {
	clock                oscillator
	filter               typed
	step                 int
	random               [16]float32
	seed                 uint32
	at, edge             float32
	low, high, gate, wet signal.Smooth
}

func newSequencer() *sequencer {
	sequencer := &sequencer{clock: newOscillator(4), filter: newTyped(0, 6), seed: 0x9e3779b9, low: signal.Smooth{Value: signal.Log2(200)},
		high: signal.Smooth{Value: signal.Log2(3500)}, wet: signal.Smooth{Value: 1}}
	for i := range sequencer.random {
		sequencer.random[i] = sequencer.roll()
	}
	return sequencer
}

// roll returns a random number from 0 to 1 (xor shift, G. Marsaglia).
func (s *sequencer) roll() float32 {
	s.seed ^= s.seed << 13
	s.seed ^= s.seed >> 17
	s.seed ^= s.seed << 5
	return float32(s.seed>>8) / (1 << 24)
}

func (s *sequencer) place(pattern, steps int) float32 {
	slope := float32(s.step) / float32(steps-1)
	switch pattern {
	case 0:
		return slope
	case 1:
		return 1 - slope
	case 2:
		return groove[s.step]
	case 3:
		return leaps[s.step]
	}
	return s.random[s.step]
}

func (s *sequencer) Process(samples, knobs []float32, context *Context) {
	s.play([][]float32{samples}, knobs, context)
}
func (s *sequencer) ProcessStereo(left, right, knobs []float32, context *Context) {
	s.play([][]float32{left, right}, knobs, context)
}

func (s *sequencer) play(sides [][]float32, knobs []float32, context *Context) {
	rate := sweepTarget(knobs[2], knobs[3], context)
	steps, kind := choice(knobs[1], 17), choice(knobs[4], 3)
	low, high := signal.Log2(knobs[5]), signal.Log2(knobs[6])
	s.step %= steps
	place := s.place(choice(knobs[0], 5), steps)
	// from 3 ms, which does not click, to most of a step
	glide := 1 / (0.003*Rate + 0.4*knobs[8]/100*Rate/rate)
	for i := range sides[0] {
		before := s.clock.Phase
		phase := s.clock.next(rate)
		if phase < before {
			s.step = (s.step + 1) % steps
			if s.roll() < 0.25 {
				s.random[s.step] = s.roll()
			}
			place = s.place(choice(knobs[0], 5), steps)
		}
		s.at += glide * (place - s.at)
		l := s.low.Next(low)
		s.filter.tune(signal.Exp2(l+s.at*(s.high.Next(high)-l)), knobs[7], kind)
		open := float32(0)
		if phase < 0.5 {
			open = 1
		}
		s.edge += 0.007 * (open - s.edge)
		level, wet := 1-s.gate.Next(knobs[9]/100)*(1-s.edge), s.wet.Next(knobs[10]/100)
		for side, samples := range sides {
			samples[i] = blend(samples[i], 2*signal.Tanh(0.7*level*s.filter.process(side, samples[i])), wet)
		}
	}
}
