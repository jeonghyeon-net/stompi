package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "sub-fuzz", Title: "Octave-Down Fuzz", Group: "drive",
		About: "Square waves one and two octaves under every single note",
		New:   newSubFuzz,
		Parameters: driveParameters(percentKnob("fuzz", "Fuzz", 0, 50), percentKnob("down", "One down", 0, 70),
			percentKnob("down2", "Two down", 0, 30), percentKnob("tone", "Tone", 0, 45))})
}

// subFuzz clips a note to a square, lets it count two flip-flops, which play
// one and two octaves down, and cuts the note out in their time, as loud as
// it was played.
type subFuzz struct {
	drive
	hiss, rectified      signal.OnePole
	melody               melody
	picks                picks
	one, two             divider
	frequency            float32 // log2 Hz
	single               float32 // 1 for a note, 0 for a chord
	loud                 signal.Envelope
	gain, under, deepest signal.Smooth
	bend                 signal.Bend
	levels, subs         [MaxFrames]float32
	tone                 section
}

func newSubFuzz() Block {
	fuzz := &subFuzz{hiss: pole(2000, 1), rectified: pole(20, 1), melody: newMelody(), frequency: octaves(110)}
	fuzz.loud.Times(0.0003, 0.08)
	fuzz.one.init()
	fuzz.two.init()
	return fuzz
}

func (s *subFuzz) Process(samples, knobs []float32, _ *Context) {
	s.part(samples, knobs)
	s.tone.aim(signal.LowPass, turned(knobs[3], 300, 6000), 0.7071, 0)
	s.frequency += settle(0.011, len(samples)) * (octaves(s.melody.note) - s.frequency)
	s.one.tune(hertz(s.frequency))
	s.two.tune(hertz(s.frequency) / 2)
	gain := turned(knobs[0], 3, 300)
	for i, in := range samples {
		value, _ := s.hiss.Process(in)
		s.picks.next(in)
		s.melody.next(value, s.picks.onsets)
		target := float32(1)
		if s.melody.chord {
			target = 0
		}
		s.single += 0.002 * (target - s.single)
		_, half := s.rectified.Process(max(value, 0))
		level := s.loud.Next(value)
		s.one.next(half, 0, level)
		s.two.next(s.one.flip, 0, level)
		s.levels[i] = level
		under, deepest := s.under.Next(knobs[1]/100), s.deepest.Next(knobs[2]/100)
		samples[i] = s.gain.Next(gain) * in
		s.subs[i] = s.single * (under*s.one.flip + 1.6*deepest*s.two.flip)
	}
	values := s.up(samples)
	s.bend.Process(values)
	s.down(samples, values)
	for i, value := range samples {
		samples[i] = s.levels[i] * (0.6*value + 1.2*s.subs[i])
	}
	filtered(samples, &s.tone)
	s.join(samples, knobs, -1.2)
}
