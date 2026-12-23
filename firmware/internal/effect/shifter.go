package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "shifter", Title: "Pitch Shifter", Group: "pitch",
		About: "Turns your guitar into a baritone, or moves it by up to two octaves",
		New:   newShifter, Parameters: []Parameter{
			{Name: "shift", Title: "Shift", Unit: "semitones", Min: -24, Max: 24, Default: -7},
			{Name: "fine", Title: "Fine", Unit: "cents", Min: -100, Max: 100},
			percentKnob("mix", "Mix", 0, 100),
			{Name: "tone", Title: "Tone", Unit: "Hz", Min: 200, Max: 10000, Default: 10000, Log: true},
			{Name: "delay", Title: "Delay", Unit: "ms", Max: 500},
			{Name: "feedback", Title: "Feedback", Unit: "%", Max: 90},
			{Name: "second", Title: "Second shift", Unit: "semitones", Min: -24, Max: 24, Default: 5},
			percentKnob("level", "Second level", 0, 0),
		}})
}

// shifter plays whole chords at another pitch, or at two. Delayed and fed back,
// each repeat is shifted again, up or down a stair.
type shifter struct {
	tape            pitchTape
	voices          [2]pitchVoice
	line            *signal.Delay
	semitones       [2]signal.Smooth
	level           signal.Smooth // of the second voice
	low             signal.StateVariable
	frequency       float32 // log2, smoothed
	delay           float32
	wet, dry, again signal.Smooth
	started         bool
}

func newShifter() Block {
	tape := newChordTape()
	return &shifter{tape: tape, voices: [2]pitchVoice{newPitchVoice(&tape), newPitchVoice(&tape)}, line: signal.NewDelay(Rate/2 + MaxFrames)}
}

// works reports whether a knob does anything: the second shift is heard at a level only.
func (*shifter) works(knob int, _ bool, knobs func(int) float32) bool {
	return knob != 6 || knobs(7) > 0
}

func (s *shifter) Process(samples, knobs []float32, _ *Context) {
	semitones := [2]float32{float32(math.Round(float64(knobs[0]))) + knobs[1]/100, float32(math.Round(float64(knobs[6])))}
	delay := knobs[4]*Rate/1000 + 1
	wet, dry := even(knobs[2])
	wet /= 1 + 0.6*knobs[5]/100 // the repeats add up
	if !s.started {
		s.started = true
		s.semitones[0].Value, s.semitones[1].Value = semitones[0], semitones[1]
		s.frequency, s.delay = octaves(knobs[3]), delay
		s.wet.Value, s.dry.Value, s.level.Value = wet, dry, knobs[7]/100
	}
	s.frequency += settle(0.0016, len(samples)) * (octaves(knobs[3]) - s.frequency)
	s.low.Tune(hertz(s.frequency), 0.707)
	for i, in := range samples {
		s.delay += min(max(0.0005*(delay-s.delay), -0.5), 0.5)
		if s.tape.count == 0 {
			highest := s.semitones[0].Value
			if s.level.Value > 0.001 {
				highest = max(highest, s.semitones[1].Value)
			}
			s.tape.tune(ratio(highest))
		}
		s.tape.write(in + s.again.Next(knobs[5]/100)*signal.Tanh(s.line.Read(s.delay)))
		output := s.voices[0].next(&s.tape, ratio(s.semitones[0].Next(semitones[0])))
		second := ratio(s.semitones[1].Next(semitones[1]))
		if level := s.level.Next(knobs[7] / 100); level > 0.001 {
			output = (output + level*s.voices[1].next(&s.tape, second)) / float32(math.Sqrt(float64(1+level*level)))
		}
		output, _, _ = s.low.Process(output)
		s.line.Write(output)
		if s.delay > 1.5 {
			output = s.line.Read(s.delay)
		}
		samples[i] = s.dry.Next(dry)*in + s.wet.Next(wet)*output
	}
}
