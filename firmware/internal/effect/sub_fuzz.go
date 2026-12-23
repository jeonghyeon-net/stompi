package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "sub-fuzz", Title: "Octave-Down Fuzz", Group: "drive",
		About: "A square bass one and two octaves under the lowest string you play",
		New:   newSubFuzz,
		Parameters: driveParameters(percentKnob("fuzz", "Fuzz", 0, 50), percentKnob("down", "One down", 0, 50),
			percentKnob("down2", "Two down", 0, 28), percentKnob("tone", "Tone", 0, 75))})
}

// subFuzz clips a note to a square, lets it count two flip-flops, which play
// one and two octaves down, as loud as it was played, with their harmonics lifted, as a
// guitar speaker plays little else of them. A chord would only confuse
// them, so there two oscillators play that under its lowest string.
type subFuzz struct {
	drive
	hiss, rectified      signal.OnePole
	melody               melody
	picks                picks
	one, two             divider
	lowest               [2]signal.Oscillator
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
	tone, edge, growl    section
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
	s.tone.aim(signal.LowPass, turned(knobs[3], 300, 2840), 0.7071, 0)
	pace := float32(0.011)
	if s.melody.chord && near(s.melody.note, hertz(s.frequency), 0.045) {
		pace = 1 // it is the same string, heard less exactly
	}
	s.frequency += settle(pace, len(samples)) * (octaves(s.melody.note) - s.frequency)
	s.one.tune(hertz(s.frequency))
	s.two.tune(hertz(s.frequency) / 2)
	gain, octave := turned(knobs[0], 3, 300), hertz(s.frequency)/2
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
		level /= float32(math.Sqrt(float64(1 + 16*level*level)))
		s.levels[i] = level
		under, deepest := s.under.Next(knobs[1]/100), s.deepest.Next(knobs[2]/100)
		samples[i] = s.gain.Next(gain) * in
		one := blend(signal.Bent(5*signal.Sine(s.lowest[0].Next(octave))), s.one.flip, s.single)
		two := blend(signal.Bent(5*signal.Sine(s.lowest[1].Next(octave/2))), s.two.flip, s.single)
		_, _, s.subs[i] = s.rumble.Process(1.2 * level * s.ringing * (2.2*under*one + 3.6*deepest*two))
	}
	values := s.up(samples)
	s.bend.Process(values)
	s.down(samples, values)
	s.edge.aim(signal.LowShelf, 80, 0.6, -10)
	s.growl.aim(signal.Bell, 220, 0.5, 14)
	filtered(s.subs[:len(samples)], &s.edge, &s.growl)
	for i, value := range samples {
		samples[i] = 2 * signal.Bent(0.45*s.levels[i]*value+0.6*s.subs[i])
	}
	filtered(samples, &s.tone)
	s.join(samples, knobs, -7.7-0.05*(knobs[1]-50)-0.06*(knobs[2]-30))
}
