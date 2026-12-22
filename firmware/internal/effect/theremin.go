package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "theremin", Title: "Theremin", Group: "pitch",
		About: "Your notes flow into each other and never start anew",
		New:   newTheremin, Parameters: []Parameter{
			switchKnob("octave", "Octave", 1, "down", "as played", "up"),
			timeKnob("glide", "Glide", 10, 2000, 160),
			percentKnob("vibrato", "Vibrato", 0, 33),
			{Name: "rate", Title: "Vibrato rate", Unit: "Hz", Min: 2, Max: 10, Default: 5.5, Log: true},
			percentKnob("voice", "Voice", 0, 70),
			timeKnob("hand", "Volume hand", 5, 2000, 60),
			percentKnob("dry", "Dry", 0, 0),
		}})
}

// theremin is played without touching it: one hand in the air finds the pitch, so
// that every note slides from the last, and the other the volume, which no pick
// interrupts. Voice bends its sine towards the reedy sound of its low notes.
type theremin struct {
	melody     melody
	picks      picks
	heard      steadyNote
	level      signal.Envelope
	open       bool
	note       [2]float32 // log2 of the pitch, gliding
	sway       signal.Oscillator
	grown      float32
	phase      float32
	hand       [2]float32
	body       signal.StateVariable
	vibrato    signal.Smooth
	voice, dry signal.Smooth
}

// steadyNote keeps the last note of a melody when the sound breaks off, in the middle
// of which no pitch is to be found.
type steadyNote struct {
	fast, slow signal.Envelope
	note       float32 // Hz
}

func newSteadyNote() steadyNote {
	steady := steadyNote{note: 220}
	steady.fast.Times(0.002, 0.008)
	steady.slow.Times(0.03, 0.2)
	return steady
}

func (s *steadyNote) next(sample float32, melody *melody) {
	level := s.fast.Next(sample)
	if fading := level < 0.5*s.slow.Next(sample); melody.fresh || level < 0.0005 || fading {
		return
	}
	// what a chord has in common may lie octaves below its strings
	for s.note = melody.note; s.note < 78; {
		s.note *= 2
	}
}

func newTheremin() Block {
	theremin := &theremin{melody: newMelody(), heard: newSteadyNote(), note: [2]float32{octaves(220), octaves(220)}}
	theremin.level.Times(0.004, 0.12)
	theremin.body.Tune(1500, 0.8)
	return theremin
}

func (t *theremin) Process(samples, knobs []float32, _ *Context) {
	octave := float32(choice(knobs[0], 3) - 1)
	glide, hand := min(4000/(knobs[1]*Rate), 1), 2000/(knobs[5]*Rate)
	for i, in := range samples {
		t.picks.next(in)
		t.melody.next(in, t.picks.onsets)
		level := t.level.Next(in)
		t.heard.next(in, &t.melody)
		if level > 0.004 && !t.open && !t.melody.fresh {
			// the first note after a rest has none to come from
			t.open = true
			if t.hand[1] < 0.001 {
				t.note[0] = signal.Log2(t.heard.note)
				t.note[1] = t.note[0]
			}
		} else if level < 0.0015 {
			t.open = false
		}
		dry := t.dry.Next(knobs[6]/100) * in
		aim := float32(0)
		if t.open {
			aim = signal.Exp2(0.65 * signal.Log2(level/0.05))
		}
		t.hand[0] += hand * (aim - t.hand[0])
		t.hand[1] += hand * (t.hand[0] - t.hand[1])
		if t.hand[1] < 1e-6 {
			samples[i] = dry
			continue
		}
		if !t.melody.fresh {
			t.note[0] += glide * (signal.Log2(t.heard.note) - t.note[0])
		}
		t.note[1] += glide * (t.note[0] - t.note[1])
		sway := signal.Sine(t.sway.Next(knobs[3]))
		frequency := signal.Exp2(t.note[1] + octave + 0.15*t.vibrato.Next(knobs[2]/100)*sway)
		if t.phase += frequency / Rate; t.phase >= 1 {
			t.phase--
		}
		part := 0.85 * t.voice.Next(knobs[4]/100) * signal.Exp2(-frequency/3000)
		y := circle{signal.Sine(t.phase + 0.25), signal.Sine(t.phase)}.buzz(part) * (1 - 0.45*part - 0.3*part*part*part*part)
		_, band, _ := t.body.Process(y)
		samples[i] = dry + 0.065*t.hand[1]*(1+0.15*sway*t.vibrato.Value)*(y+0.8*band)
	}
}
