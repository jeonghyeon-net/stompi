package effect

import (
	"math"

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
			percentKnob("ring", "Ring", 0, 25),
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// struck tells how many frames ago the strings were struck. One frame that is louder
// than all of late is enough, so that no note comes in late.
type struck struct {
	strokes
	peak, release float32
	since         int
	deaf          bool // to strokes
}

func newStruck() struck { return struck{strokes: newStrokes(), release: pace(40), since: Rate} }

func (s *struck) next(sample float32) int {
	before := s.onsets
	s.strokes.next(sample)
	s.since++
	size := max(sample, -sample)
	if !s.deaf && (s.onsets != before || size > 2*s.peak+0.002 && s.since > Rate/14) {
		s.since = 0
	}
	s.peak = max(size, s.peak-s.release*s.peak)
	return s.since
}

// mutedStrings closes a low pass and the volume after every stroke, the filter
// first, as a palm on the strings takes the highs before the lows, and as the
// slow light cells in the low pass gates of synthesizers do.
type mutedStrings struct {
	struck                       struck
	open                         float32 // from 1, just struck, to 0
	mute, tone, thump, rest, wet ease
	loud                         ease
	sides                        [2]struct {
		filter signal.StateVariable
		body   signal.StateVariable
	}
}

func newMutedStrings() *mutedStrings { return &mutedStrings{struck: newStruck()} }

func (m *mutedStrings) Process(samples, knobs []float32, _ *Context) { m.process(knobs, samples) }

func (m *mutedStrings) ProcessStereo(left, right, knobs []float32, _ *Context) {
	m.process(knobs, left, right)
}

func (m *mutedStrings) process(knobs []float32, sides ...[]float32) {
	fall, rise := pace(knobs[0]/3), pace(1)
	tone := signal.Log2(knobs[2])
	ring := knobs[4] / 100 * knobs[4] / 100 * float32(math.Sqrt(float64(knobs[4]/100))) // evenly in dB
	// as loud however short they are, and no louder than the guitar if they ring
	loud := signal.Exp2(1.5*(1-ring) - 0.2*signal.Log2(knobs[0]/220))
	for i := range sides[0] {
		if m.struck.next(center(sides, i)) < Rate/100 {
			m.open += rise * (1 - m.open)
		} else {
			m.open -= fall * m.open
		}
		mute, rest := m.mute.next(knobs[1]/100), m.rest.next(ring)
		// what is heard falls evenly in dB, and the filter by an octave for every 5 dB
		level := rest + (1-rest)*m.open
		frequency := signal.Exp2(m.tone.next(tone) + mute*1.3*signal.Log2(level+0.002))
		thump := m.thump.next(knobs[3] / 100)
		gain := m.loud.next(loud) / (1 + 2.2*thump)
		wet, dry := even(m.wet.next(knobs[5]))
		for s, samples := range sides {
			side := &m.sides[s]
			side.filter.Tune(min(max(frequency, 60), 18000), 0.6)
			side.body.Tune(130, 1.2)
			low, _, _ := side.filter.Process(samples[i])
			_, band, _ := side.body.Process(low)
			samples[i] = dry*samples[i] + wet*soft(level*(low+7*thump*level*band)*gain)
		}
	}
}
