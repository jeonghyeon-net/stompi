package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "shifter", Title: "Pitch Shifter", Group: "pitch",
		About: "Moves whole chords by up to two octaves",
		New:   newShifter, Params: []Param{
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
	hz              float32 // log2, smoothed
	delay           float32
	wet, dry, again signal.Smooth
	started         bool
}

func newShifter() Block {
	return &shifter{tape: newPitchTape(), line: signal.NewDelay(Rate/2 + MaxFrames)}
}

func (s *shifter) Process(x, p []float32, _ *Context) {
	semitones := float32(math.Round(float64(p[0]))) + p[1]/100
	delay := p[4]*Rate/1000 + 1
	wet, dry := balance(p[2])
	if !s.started {
		s.started = true
		s.semitones.Value, s.hz, s.delay = semitones, octaves(p[3]), delay
		s.wet.Value, s.dry.Value = wet, dry
	}
	s.hz += settle(0.0016, len(x)) * (octaves(p[3]) - s.hz)
	s.low.Tune(hertz(s.hz), 0.707)
	s.tape.tune(ratio(s.semitones.Value))
	for i, in := range x {
		s.delay += min(max(0.0005*(delay-s.delay), -0.5), 0.5)
		s.tape.write(in + s.again.Next(p[5]/100)*signal.Tanh(s.line.Read(s.delay)))
		y, _, _ := s.low.Process(s.head.next(&s.tape, ratio(s.semitones.Next(semitones))))
		s.line.Write(y)
		if s.delay > 1.5 {
			y = s.line.Read(s.delay)
		}
		x[i] = s.dry.Next(dry)*in + s.wet.Next(wet)*y
	}
}
