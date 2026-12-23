package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "synthesizer", Title: "Lead Synthesizer", Group: "pitch",
		About: "A synthesizer that follows your notes",
		New:   newSynthesizer, Parameters: []Parameter{
			switchKnob("wave", "Wave", 0, "saw", "square", "triangle", "sine"),
			switchKnob("octave", "Octave", 1, "down", "as played", "up"),
			percentKnob("sub-octave", "Sub octave", 0, 40),
			{Name: "detune", Title: "Detune", Unit: "cents", Max: 100, Default: 14},
			{Name: "cutoff", Title: "Cutoff", Unit: "Hz", Min: 80, Max: 8000, Default: 500, Log: true},
			percentKnob("resonance", "Resonance", 0, 45),
			percentKnob("sweep", "Filter sweep", 0, 60),
			{Name: "decay", Title: "Sweep decay", Unit: "ms", Min: 30, Max: 3000, Default: 350, Log: true},
			{Name: "attack", Title: "Attack", Unit: "ms", Min: 4, Max: 4000, Default: 5, Log: true},
			{Name: "glide", Title: "Glide", Unit: "ms", Min: 2, Max: 2500, Default: 12, Log: true},
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// synthesizer plays two oscillators and a sub through a resonant filter, at the
// pitch and the level of the note that comes in. Each pick sweeps the filter.
type synthesizer struct {
	melody     melody
	picks      picks
	onsets     int
	level      signal.Envelope
	even       float32 // the level without the beats of a chord
	open       bool
	fresh      bool // a string was just picked
	gain       float32
	note       float32 // log2 of the pitch, gliding
	phase      [3]float32
	wave       crossfade
	sweep      float32
	cutoff     signal.Smooth // log2
	filter     signal.StateVariable
	subOctave  signal.Smooth
	resonance  signal.Smooth
	wet, dry   signal.Smooth
	cents, top signal.Smooth
}

func newSynthesizer() Block {
	synthesizer := &synthesizer{melody: newMelody(), note: octaves(220), wave: newCrossfade(0)}
	synthesizer.cutoff.Value = octaves(500)
	synthesizer.level.Times(0.002, 0.08)
	return synthesizer
}

// corner rounds the jump of a saw at the start of its period, over a frame on
// each side, so that it makes few aliases: V. Välimäki and A. Huovilainen,
// "Antialiasing Oscillators in Subtractive Synthesis" (2007).
func corner(phase, step float32) float32 {
	if phase < step {
		t := phase/step - 1
		return -t * t
	}
	if phase > 1-step {
		t := (phase-1)/step + 1
		return t * t
	}
	return 0
}

func saw(phase, step float32) float32 { return 2*phase - 1 - corner(phase, step) }

func square(phase, step float32) float32 {
	half := phase + 0.5
	if half >= 1 {
		half--
	}
	return saw(phase, step) - saw(half, step)
}

func oscillate(wave int, phase, step float32) float32 {
	switch wave {
	case 0:
		return saw(phase, step)
	case 1:
		return 0.8 * square(phase, step)
	case 2:
		return 1.4 * signal.Triangle(phase)
	}
	return 1.4 * signal.Sine(phase)
}

func (s *synthesizer) Process(samples, knobs []float32, _ *Context) {
	s.wave.set(knobs[0])
	octave := float32(int(knobs[1]+0.5) - 1)
	wet, dry := even(knobs[10])
	fall := 1 / (knobs[7] / 1000 * Rate)
	rise := 1 / (knobs[8] / 1000 * Rate)
	glide := 3 / (knobs[9] / 1000 * Rate)
	for i, in := range samples {
		s.picks.next(in)
		if s.onsets != s.picks.onsets {
			s.onsets, s.fresh = s.picks.onsets, true
		}
		s.melody.next(in, s.picks.onsets)
		level := s.level.Next(in)
		if level > 0.004 && !s.open && !s.melody.fresh {
			s.note, s.open = octaves(s.melody.note), true
		} else if level < 0.0015 {
			s.open = false
		}
		switch {
		case s.fresh && s.melody.fresh && s.melody.chord: // a chord strummed on goes on
		case s.fresh: // the last note makes room until the next is known
			if s.gain = max(s.gain-1.0/(0.003*Rate), 0); s.gain == 0 && !s.melody.fresh {
				s.fresh, s.sweep = false, 1
			}
		case s.open:
			s.gain = min(s.gain+rise, 1)
		default:
			s.gain = max(s.gain-1.0/(0.02*Rate), 0)
		}
		if s.even += 0.0016 * (level - s.even); s.gain == 0 {
			s.even = level
			samples[i] = s.dry.Next(dry) * in
			continue
		}
		s.note += min(glide, 1) * (signal.Log2(s.melody.note) - s.note)
		s.sweep -= fall * s.sweep
		step := signal.Exp2(s.note+octave) / Rate
		apart := signal.Exp2(s.cents.Next(knobs[3]) / 2400)
		steps := [...]float32{step * apart, step / apart, step * 0.5}
		for j, v := range steps {
			if s.phase[j] += v; s.phase[j] >= 1 {
				s.phase[j]--
			}
		}
		both := func(wave int) float32 {
			return oscillate(wave, s.phase[0], steps[0]) + oscillate(wave, s.phase[1], steps[1])
		}
		var output float32
		if g := s.wave.next(); g < 1 {
			output = blend(both(s.wave.from), both(s.wave.to), g)
		} else {
			output = both(s.wave.to)
		}
		sub := s.subOctave.Next(knobs[2] / 100)
		output += 2 * sub * square(s.phase[2], steps[2])
		frequency := signal.Exp2(s.cutoff.Next(signal.Log2(knobs[4])) + 5*s.top.Next(knobs[6]/100)*s.sweep)
		s.filter.Tune(min(frequency, 18000), 0.6+8*s.resonance.Next(knobs[5]/100)*s.resonance.Value)
		output, _, _ = s.filter.Process(output)
		full := 1 / float32(math.Sqrt(float64(1+0.8*sub*sub))) // as loud with a sub
		samples[i] = s.dry.Next(dry)*in + s.wet.Next(wet)*1.4*full*s.even*s.gain*signal.Tanh(0.5*output)
	}
}
