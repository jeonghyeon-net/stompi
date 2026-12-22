package effect

import (
	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// tracker follows the pitch of single notes from 30 to 1400 Hz. Every 4 ms it
// compares the last period with the one before, for every period that a note
// may have, by the normalized difference of YIN: A. de Cheveigné and
// H. Kawahara, "YIN, a fundamental frequency estimator for speech and music"
// (2002). Comparing no more than a period or so makes it know a note within
// about two periods.
type tracker struct {
	filter [2]signal.StateVariable
	past   [2 * trackSize]float32
	at     int
	frames int
	look
	frequency float32 // the note, which stays when it cannot tell
	sure      bool    // whether it hears a note now
	guess     float32 // the last reading, which the next must confirm
}

// look is one reading. Long periods take the most work, so it goes on from one
// frame of the copy to the next, up to 1.5 ms for the lowest notes.
type look struct {
	busy   bool
	sound  []float32
	energy [trackSize]float32     // of the last frames, by their number
	unlike [trackLong + 2]float32 // of each period
	lag    int                    // the next one
	least  float32
}

const (
	trackEvery = 8 // frames to one of its copy
	trackSize  = 512
	trackHop   = 24
	trackLong  = Rate / trackEvery / 30
	trackShort = Rate / trackEvery / 1400
	trackWork  = 3000 // frames that it compares at a time
)

func newTracker() tracker {
	tracker := tracker{frequency: 220}
	tracker.filter[0].Tune(1300, 0.541)
	tracker.filter[1].Tune(1300, 1.307)
	return tracker
}

// next takes a frame and reports whether it has just looked.
func (t *tracker) next(sample float32) bool {
	sample, _, _ = t.filter[0].Process(sample)
	sample, _, _ = t.filter[1].Process(sample)
	if t.frames++; t.frames%trackEvery != 0 {
		return false
	}
	t.at = (t.at + 1) % trackSize
	t.past[t.at], t.past[t.at+trackSize] = sample, sample
	if !t.busy {
		if t.frames < trackHop*trackEvery {
			return false
		}
		t.frames = 0
		t.begin(t.past[t.at+1:][:trackSize])
	}
	if t.busy = !t.compare(); t.busy {
		return false
	}
	before := float32(0)
	if t.sure {
		before = Rate / trackEvery / t.frequency
	}
	frequency := t.note(before)
	if r := frequency / t.guess; r > 0.97 && r < 1.03 {
		t.frequency, t.sure = frequency, true
	} else {
		t.sure = false
	}
	t.guess = max(frequency, 1)
	return true
}

func (l *look) begin(sound []float32) {
	l.sound, l.lag, l.least = sound, trackShort-1, 1
	for i := range l.energy[1:] {
		v := sound[trackSize-1-i]
		l.energy[i+1] = l.energy[i] + v*v
	}
	if l.energy[trackLong] < 1e-6*trackLong { // -60 dB
		l.lag = len(l.unlike)
	}
}

// difference is how much the last frames differ from those lag before, against
// their energy: 0 for a period, 1 for noise.
func (l *look) difference(lag, width int) float32 {
	end := l.sound[trackSize-width:]
	return signal.Differ(end, l.sound[trackSize-width-lag:]) / (l.energy[width] + l.energy[width+lag] - l.energy[lag] + 1e-9)
}

// bottom returns where the bottom of a dip lies, between frames.
func (l *look) bottom(lag int) (at, depth float32) {
	dip := l.unlike[lag-1 : lag+2]
	v := vertex(dip[0], dip[1], dip[2])
	return float32(lag) + v, dip[1] - 0.25*(dip[0]-dip[2])*v
}

// compare goes on with the periods, and reports whether it is done.
func (l *look) compare() bool {
	unlike := &l.unlike
	for work := 0; l.lag < len(unlike); l.lag++ {
		if work > trackWork {
			return false
		}
		lag := l.lag
		width := max((lag+lag/4)&^3, 24)
		unlike[lag] = l.difference(lag, width)
		work += width
		if i := lag - 1; i >= trackShort && unlike[i] <= unlike[i-1] && unlike[i] <= unlike[lag] {
			_, depth := l.bottom(i)
			if l.least = min(l.least, max(depth, 0)); l.least < 0.01 {
				break // no longer period can be much better
			}
		}
	}
	return true
}

// note returns the pitch that the periods tell, or 0. The period before counts
// even when a string that rings along makes a longer one fit a little better.
func (l *look) note(before float32) float32 {
	if l.least > 0.15 {
		return 0
	}
	unlike := &l.unlike
	for lag := trackShort; lag <= min(l.lag-1, trackLong); lag++ {
		if unlike[lag] > unlike[lag-1] || unlike[lag] > unlike[lag+1] {
			continue
		}
		at, depth := l.bottom(lag)
		worst := l.least + 0.05 + 0.7/float32(lag*lag)
		if r := at / before; r > 0.97 && r < 1.03 {
			worst = max(worst, 0.2)
		}
		if depth > worst {
			continue
		}
		// more periods tell it more exactly, as long as they fit
		best := float32(0.08)
		for n := 2; n <= 16; n++ {
			far := at * float32(n)
			if far > trackLong {
				break
			}
			m := int(far + 0.5)
			w := max(m/2&^3, 24)
			a, b, c := l.difference(m-1, w), l.difference(m, w), l.difference(m+1, w)
			if v := vertex(a, b, c); v > -1 && v < 1 && b < best+0.02 {
				at, best = (float32(m)+v)/float32(n), min(best, b)
			}
		}
		return Rate / trackEvery / at
	}
	return 0
}

// melody is the note to play along with: the one that the tracker hears, or the
// lowest string of a chord. What the strings of a chord have in common lies an
// octave or more below them, where none of them sounds, so the spectrum has the
// last word on whether a note is there.
type melody struct {
	tracker
	spectrum spectrum
	note     float32 // Hz
	picks    int     // that it has heard of
	since    int     // frames since the last
	fresh    bool    // the note after it is not known yet
	chord    bool
	loudest  float32 // of late
	low      float32 // the lowest string as last heard
	agreed   int     // how often in a row it was the same
	moved    int     // how often in a row the tracker heard another note
}

func newMelody() melody {
	return melody{tracker: newTracker(), spectrum: spectrum{transform: signal.NewTransform(spectrumSize)}, note: 220}
}

// next takes a frame, and how many picks there were so far.
func (m *melody) next(sample float32, picks int) {
	if m.since++; picks != m.picks {
		m.picks = picks
		// the strings of a chord come one after another
		if strummed := m.since < Rate/8 && (m.fresh || m.chord); !strummed {
			m.since, m.fresh, m.agreed, m.moved = 0, true, 0, 0
		}
	}
	if !m.tracker.next(sample) || m.since < Rate/150 { // the last note is still in what it hears
		return
	}
	level := m.energy[64]
	m.loudest = max(0.985*m.loudest, level)
	if level < 0.0003*m.loudest { // a string let go squeaks
		return
	}
	same := m.sure && !m.fresh && near(m.frequency, m.note, 0.08)
	late := m.since > Rate/3
	if late && (same || !m.sure) {
		if m.moved = 0; same {
			m.note = m.frequency
		}
		return
	}
	width := min((m.since-Rate/200)/trackEvery, trackSize)
	if late {
		width = trackSize * 2 / 3
	}
	m.spectrum.hear(m.past[m.at+1:][:trackSize], width)
	low, there, clear := m.spectrum.lowest(), m.sure && m.spectrum.has(m.frequency), m.least < 0.03
	switch {
	case same && (there || clear && (low == 0 || near(low, m.note, 0.2))):
		m.note, m.moved = m.frequency, 0
		return
	case there && (clear || low > 0.92*m.frequency) && (m.fresh || !m.chord || low < 1.5*m.frequency):
		if m.moved++; m.fresh && clear || m.moved > 1 && (clear || !m.chord) || m.moved > 5 {
			m.note, m.fresh, m.chord, m.agreed = m.frequency, false, false, 0
		}
		return
	}
	m.moved = 0
	if late || low == 0 || clear && !m.sure || m.since < Rate/22 || level < 0.1*m.loudest {
		return
	}
	if near(low, m.low, 0.02) {
		m.agreed++
	} else {
		m.agreed = 0
	}
	m.low = low
	if m.agreed >= 3 && m.fresh || m.chord && near(low, m.note, 0.05) || m.agreed >= 4 && (low < m.note || !m.spectrum.has(m.note)) {
		m.note, m.fresh = low, false
	}
	m.chord = m.chord || m.agreed >= 2
}

// near reports whether two frequencies are the same but for a part.
func near(one, other, part float32) bool {
	return one > (1-part)*other && other > (1-part)*one
}

// spectrum is what sounds below 700 Hz.
type spectrum struct {
	transform *signal.Transform
	sound     [spectrumSize]float32
	bins      [spectrumSize]float32
	size      [128]float32 // the power of each
	most      float32
	width     int
}

const (
	spectrumSize = 1024
	spectrumStep = float32(Rate) / trackEvery / spectrumSize // Hz
)

// hear takes the last frames of a sound, as many as width.
func (s *spectrum) hear(sound []float32, width int) {
	clear(s.sound[:])
	s.width = width
	turn := 1 / float32(width)
	for i, v := range sound[len(sound)-width:] {
		s.sound[i] = v * (1 - signal.Sine((float32(i)+0.5)*turn+0.25))
	}
	s.transform.Forward(s.bins[:], s.sound[:])
	s.most = 1e-9
	for k := range s.size {
		i := k&^3<<1 | k&3 // as the transform keeps its bins
		real, imaginary := s.bins[i], s.bins[i+4]
		s.size[k] = real*real + imaginary*imaginary
		s.most = max(s.most, s.size[k])
	}
}

// has reports whether something sounds at a frequency, or at least at five and
// seven times as much, where the strings of a common chord have nothing.
func (s *spectrum) has(frequency float32) bool {
	at := frequency / spectrumStep
	return at > float32(len(s.size)-3) || s.about(at, s.faint(at, 0.004, 0.06)) > 0 || s.about(5*at, 0.004) > 0 && s.about(7*at, 0.004) > 0
}

// faint returns how faint a partial may be: more so once it has heard enough of
// it to tell it from the next.
func (s *spectrum) faint(at, enough, early float32) float32 {
	if at*float32(s.width) > 3.2*spectrumSize {
		return enough
	}
	return early
}

// lowest returns the lowest note that sounds, or 0. Its first partial may be
// faint next to the others, but then the next two are not.
func (s *spectrum) lowest() float32 {
	for k := 11; k < len(s.size)-1; k++ {
		if !s.top(k, 0.004) {
			continue
		}
		at := s.exact(k)
		two, three := s.about(2*at, 0.02), s.about(3*at, 0.02)
		if two > 0 && three > 0 && s.top(k, s.faint(at, 0.004, 0.1)) || (two > 0 || three > 0) && s.top(k, 0.1) {
			// while it has heard little, the higher ones tell it more exactly
			short := 1 - float32(s.width)/trackSize
			sum, weight := at, float32(1)
			if two > 0 {
				sum, weight = sum+2*short*two, weight+4*short
			}
			if three > 0 {
				sum, weight = sum+3*short*three, weight+9*short
			}
			return spectrumStep * sum / weight
		}
	}
	return 0
}

// top reports whether a partial lies at a bin or next to it, and is no fainter
// than a part of the loudest.
func (s *spectrum) top(bin int, part float32) bool {
	return s.size[bin] > part*s.most && s.size[bin] >= s.size[bin-1] && s.size[bin] > s.size[bin+1]
}

// about returns where near a place the first top lies, or 0.
func (s *spectrum) about(at, part float32) float32 {
	bin, reach := int(at+0.5), 1+340/s.width
	for k := max(bin-reach, 1); k <= min(bin+reach, len(s.size)-2); k++ {
		if s.top(k, part) {
			return s.exact(k)
		}
	}
	return 0
}

// exact returns where between the bins the top at one of them lies.
func (s *spectrum) exact(bin int) float32 {
	return float32(bin) + vertex(-signal.Log2(s.size[bin-1]), -signal.Log2(s.size[bin]), -signal.Log2(s.size[bin+1]))
}

// vertex is where the parabola through three points a step apart is lowest,
// from the middle one.
func vertex(before, middle, after float32) float32 {
	denominator := before - 2*middle + after
	if denominator <= 0 {
		return 0
	}
	return min(max(0.5*(before-after)/denominator, -1), 1)
}
