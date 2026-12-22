package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "shifter", Title: "Pitch Shifter", Group: "pitch",
		About: "Moves whole chords by up to two octaves",
		New:   newShifter, Parameters: []Parameter{
			{Name: "shift", Title: "Shift", Unit: "semitones", Min: -24, Max: 24, Default: 7},
			{Name: "fine", Title: "Fine", Unit: "cents", Min: -100, Max: 100},
			percentKnob("mix", "Mix", 0, 50),
			{Name: "tone", Title: "Tone", Unit: "Hz", Min: 300, Max: 16000, Default: 9000, Log: true},
			{Name: "delay", Title: "Delay", Unit: "ms", Max: 500},
			{Name: "feedback", Title: "Feedback", Unit: "%", Max: 80},
		}})
}

// shifter plays whole chords at another pitch. Delayed and fed back, each
// repeat is shifted again, up or down a stair.
type shifter struct {
	tape            pitchTape
	head            pitchHead
	line            *signal.Delay
	semitones       signal.Smooth
	low             signal.StateVariable
	frequency       float32 // log2, smoothed
	delay           float32
	wet, dry, again signal.Smooth
	started         bool
}

func newShifter() Block {
	return &shifter{tape: newPitchTape(), line: signal.NewDelay(Rate/2 + MaxFrames)}
}

func (s *shifter) Process(samples, knobs []float32, _ *Context) {
	semitones := float32(math.Round(float64(knobs[0]))) + knobs[1]/100
	delay := knobs[4]*Rate/1000 + 1
	wet, dry := balance(knobs[2])
	if !s.started {
		s.started = true
		s.semitones.Value, s.frequency, s.delay = semitones, octaves(knobs[3]), delay
		s.wet.Value, s.dry.Value = wet, dry
	}
	s.frequency += settle(0.0016, len(samples)) * (octaves(knobs[3]) - s.frequency)
	s.low.Tune(hertz(s.frequency), 0.707)
	s.tape.tune(ratio(s.semitones.Value))
	for i, in := range samples {
		s.delay += min(max(0.0005*(delay-s.delay), -0.5), 0.5)
		s.tape.write(in + s.again.Next(knobs[5]/100)*signal.Tanh(s.line.Read(s.delay)))
		output, _, _ := s.low.Process(s.head.next(&s.tape, ratio(s.semitones.Next(semitones))))
		s.line.Write(output)
		if s.delay > 1.5 {
			output = s.line.Read(s.delay)
		}
		samples[i] = s.dry.Next(dry)*in + s.wet.Next(wet)*output
	}
}
