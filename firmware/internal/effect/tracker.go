package effect

import (
	"slices"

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

// melody is the note to play along with. It is the one that the tracker hears.
// A chord has none that is sure: then it is the lowest of its strings, which stays
// until the next pick or a note beyond doubt.
type melody struct {
	tracker
	lowest lowest
	note   float32 // Hz
	picks  int     // that it has heard of
	since  int     // frames since the last
	fresh  bool    // the note after it is not known yet
	chord  bool
	again  bool // the lowest string is still to be heard without what came before
}

func newMelody() melody {
	return melody{tracker: newTracker(), lowest: lowest{step: lowestSteps}, note: 220}
}

// next takes a frame, and how many picks there were so far.
func (m *melody) next(sample float32, picks int) {
	if m.since++; picks != m.picks {
		m.picks, m.since, m.fresh, m.again, m.lowest.step = picks, 0, true, false, lowestSteps
	}
	looked := m.tracker.next(sample)
	if m.since < Rate/150 { // the last note is still in what it hears
		return
	}
	if m.lowest.step < lowestSteps && m.since%16 == 0 && m.lowest.next() {
		m.note, m.fresh, m.chord = m.lowest.note(), false, true
	}
	if !looked {
		return
	}
	if m.sure {
		// as strings die away, what they have in common may fit better, far below
		part := m.note / m.frequency
		whole := float32(int(part + 0.5))
		below := whole >= 2 && max(part-whole, whole-part) < 0.04*whole
		if m.fresh || m.since < Rate/10 || !below && (!m.chord || m.least < 0.01) {
			m.note, m.fresh, m.chord, m.again, m.lowest.step = m.frequency, false, false, false, lowestSteps
		}
		return
	}
	if m.lowest.step == lowestSteps && (m.fresh && m.since > Rate/45 || m.again && m.since > trackSize*trackEvery) {
		m.again = !m.again
		m.lowest.begin(m.past[m.at+1:][:trackSize])
	}
}

// lowest finds the lowest string that sounds in a chord, by the strength of each
// half step of the two lowest octaves, one at a time since that takes a while.
type lowest struct {
	sound    [trackSize / 4]float32
	strength [lowestSteps]float32
	step     int
}

const (
	lowestSteps = 26
	lowestNote  = 70 // Hz
)

func (l *lowest) begin(sound []float32) {
	for i := range l.sound {
		four := sound[4*i:][:4]
		l.sound[i] = (four[0] + four[1] + four[2] + four[3]) * (1 - signal.Sine(float32(i)/float32(len(l.sound))+0.25))
	}
	l.step = 0
}

// next hears one half step, and reports whether it was the last.
func (l *lowest) next() bool {
	var turn signal.Spin
	turn.Tune(lowestNote * ratio(float32(l.step)) * 4 * trackEvery)
	var real, imaginary float32
	for _, v := range l.sound {
		real += v * turn.Cosine
		imaginary += v * turn.Sine
		turn.Next()
	}
	l.strength[l.step] = real*real + imaginary*imaginary + 1e-12
	l.step++
	return l.step == lowestSteps
}

func (l *lowest) note() float32 {
	most := slices.Max(l.strength[:])
	for step := 1; step < lowestSteps-1; step++ {
		if a, b, c := l.strength[step-1], l.strength[step], l.strength[step+1]; b > 0.2*most && b >= a && b > c {
			return lowestNote * ratio(float32(step)+vertex(-signal.Log2(a), -signal.Log2(b), -signal.Log2(c)))
		}
	}
	return 110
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
