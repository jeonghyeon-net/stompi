package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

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
	ringing              float32 // 1 while the note goes on
	rumble               signal.StateVariable
	loud, brief          signal.Envelope
	lately               float32 // the loudness of the last 0.2 s
	struck               int     // frames since it rose above that
	gain, under, deepest signal.Smooth
	bend                 signal.Bend
	levels, subs         [MaxFrames]float32
	tone                 section
}

func newSubFuzz() Block {
	fuzz := &subFuzz{hiss: pole(2000, 1), rectified: pole(20, 1), melody: newMelody(), frequency: octaves(110)}
	fuzz.loud.Times(0.0003, 0.08)
	fuzz.brief.Times(0.0003, 0.02)
	fuzz.rumble.Tune(18, math.Sqrt2/2)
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
		if s.melody.chord || s.single < 0.5 && s.struck > Rate/5 {
			target = 0 // until the next pick, or it would burst in as the chord dies
		}
		s.single += 0.002 * (target - s.single)
		_, half := s.rectified.Process(max(value, 0))
		level := s.loud.Next(value)
		s.lately += 0.0001 * (level - s.lately)
		if s.struck++; level > 1.4*s.lately {
			s.struck = 0
		}
		if target = 1; s.brief.Next(value) < 0.2*level {
			target = 0 // the string is damped
		}
		s.ringing += 0.002 * (target - s.ringing)
		s.one.next(half, 0, level)
		s.two.next(s.one.flip, 0, level)
		level /= float32(math.Sqrt(float64(1 + 6*level*level)))
		s.levels[i] = level
		under, deepest := s.under.Next(knobs[1]/100), s.deepest.Next(knobs[2]/100)
		samples[i] = s.gain.Next(gain) * in
		_, _, s.subs[i] = s.rumble.Process(1.2 * level * s.single * s.ringing * (under*s.one.flip + 2*deepest*s.two.flip))
	}
	values := s.up(samples)
	s.bend.Process(values)
	s.down(samples, values)
	for i, value := range samples {
		samples[i] = 0.6*s.levels[i]*value + s.subs[i]
	}
	filtered(samples, &s.tone)
	s.join(samples, knobs, -1.2)
}
