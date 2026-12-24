package signal

import "math"

// Stage is a resistor and a capacitor, each with its own gain to the output: a
// low of 1 and a high of -1 pass every frequency and turn its phase, 0 and 1
// let only the highs through.
type Stage struct {
	Low, High float32
	Corner    float32 // Hz, or 0 when it moves with the chain
}

// Phases is a chain of stages with feedback from its end to its start, solved
// within the frame. The capacitors keep their voltage while the corners move,
// as in the circuit.
type Phases struct {
	stages []phase
	rate   float32
	rail   float32
}

type phase struct {
	high, apart  float32 // the gain of the highs, and how much more the lows have
	gain, charge float32
	moves        bool
}

// NewPhases makes a chain in which what is fed back stops at the rail.
func NewPhases(rate, rail float32, stages ...Stage) *Phases {
	p := &Phases{rate: rate, rail: rail}
	for _, stage := range stages {
		p.stages = append(p.stages, phase{high: stage.High, apart: stage.Low - stage.High, gain: p.gain(stage.Corner), moves: stage.Corner == 0})
	}
	return p
}

func (p *Phases) gain(corner float32) float32 {
	if !(corner > 0) { // nor is NaN
		return 0
	}
	g := Tan(math.Pi * min(corner/p.rate, 0.49))
	return g / (1 + g)
}

// Process puts the chain behind samples, with a corner for each frame.
func (p *Phases) Process(samples, corners []float32, feedback float32) {
	for i, sample := range samples {
		if !(sample > -1e6 && sample < 1e6) { // nor is NaN
			sample = 0
		}
		gain := p.gain(corners[i])
		for k := range p.stages {
			if s := &p.stages[k]; s.moves {
				s.gain = gain
			}
		}
		if feedback != 0 {
			sample += feedback * p.end(sample, feedback)
		}
		for k := range p.stages {
			s := &p.stages[k]
			half := s.gain * (sample - s.charge)
			low := s.charge + half
			s.charge = low + half
			sample = s.high*sample + s.apart*low
		}
		samples[i] = sample
	}
}

// end tells what will come out of the chain, which is a slope times what goes in
// and what the capacitors hold.
func (p *Phases) end(sample, feedback float32) float32 {
	slope, held := float32(1), float32(0)
	for k := range p.stages {
		s := &p.stages[k]
		through := s.high + s.apart*s.gain
		slope *= through
		held = held*through + s.apart*(1-s.gain)*s.charge
	}
	return min(max((slope*sample+held)/max(1-feedback*slope, 0.01), -p.rail), p.rail)
}
