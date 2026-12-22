package effect

import (
	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "muted-strings", Title: "Muted Strings", Group: "filter",
		About: "Every note short and round, as under your palm",
		New:   func() Block { return newMutedStrings() },
		Parameters: []Parameter{
			timeKnob("length", "Length", 40, 2000, 220),
			percentKnob("mute", "Mute", 0, 60),
			frequencyKnob("tone", "Tone", 400, 10000, 2500),
			percentKnob("thump", "Thump", 0, 20),
			percentKnob("ring", "Ring", 0, 8),
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// strokes tells how long ago a string was struck, also one struck too softly for
// picks: then the level rises.
type strokes struct {
	picks
	peak, slow, release, follow float32
	ago                         int // frames
}

func newStrokes() strokes {
	return strokes{slow: -120, release: pace(20), follow: pace(40), ago: Rate}
}

func (s *strokes) next(sample float32) int {
	before := s.onsets
	s.picks.next(sample)
	now := ride(&s.peak, max(sample, -sample), s.release)
	if s.ago++; s.ago > Rate/14 && (s.onsets != before || now > s.slow+6 && now > -60) {
		s.ago = 0
	}
	s.slow += s.follow * (now - s.slow)
	return s.ago
}

// mutedStrings closes a low pass and the volume after every stroke, the filter
// first, as a palm on the strings takes the highs before the lows, and as the
// slow light cells in the low pass gates of synthesizers do.
type mutedStrings struct {
	strokes                      strokes
	open                         float32 // from 1, just struck, to 0
	mute, tone, thump, rest, wet ease
	sides                        [2]struct {
		filter signal.StateVariable
		body   signal.StateVariable
	}
}

func newMutedStrings() *mutedStrings { return &mutedStrings{strokes: newStrokes()} }

func (m *mutedStrings) Process(samples, knobs []float32, _ *Context) { m.process(knobs, samples) }

func (m *mutedStrings) ProcessStereo(left, right, knobs []float32, _ *Context) {
	m.process(knobs, left, right)
}

func (m *mutedStrings) process(knobs []float32, sides ...[]float32) {
	fall, rise := pace(knobs[0]/3), pace(1)
	tone := signal.Log2(knobs[2])
	for i := range sides[0] {
		if ago := m.strokes.next(center(sides, i)); ago < Rate/100 {
			m.open += rise * (1 - m.open)
		} else {
			m.open -= fall * m.open
		}
		mute, rest := m.mute.next(knobs[1]/100), m.rest.next(knobs[4]/100)
		// what is heard falls evenly in dB, and the filter by an octave for every 5 dB
		level := rest + (1-rest)*m.open
		frequency := signal.Exp2(m.tone.next(tone) + mute*1.3*signal.Log2(level+0.002))
		thump, wet := m.thump.next(knobs[3]/100), m.wet.next(knobs[5]/100)
		for s, samples := range sides {
			side := &m.sides[s]
			side.filter.Tune(min(max(frequency, 60), 18000), 0.6)
			side.body.Tune(130, 1.2)
			low, _, _ := side.filter.Process(samples[i])
			_, band, _ := side.body.Process(low)
			samples[i] = blend(samples[i], soft(level*(low+7*thump*level*band)*1.9/(1+1.5*thump)), wet)
		}
	}
}
