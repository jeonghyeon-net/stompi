package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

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
	frequency := t.note()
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

// note returns the pitch that the periods tell, or 0.
func (l *look) note() float32 {
	if l.least > 0.15 {
		return 0
	}
	unlike := &l.unlike
	for lag := trackShort; lag <= min(l.lag-1, trackLong); lag++ {
		if unlike[lag] > unlike[lag-1] || unlike[lag] > unlike[lag+1] {
			continue
		}
		at, depth := l.bottom(lag)
		if depth > l.least+0.05+0.7/float32(lag*lag) {
			continue
		}
		// a few periods tell it more exactly, and many more so
		for n := 4; n <= 16; n *= 4 {
			far := at * float32(n)
			if far > trackLong {
				break
			}
			m := int(far + 0.5)
			w := max(m/2&^3, 24)
			a, b, c := l.difference(m-1, w), l.difference(m, w), l.difference(m+1, w)
			if v := vertex(a, b, c); v > -1 && v < 1 && b < 0.1 {
				at = (float32(m) + v) / float32(n)
			}
		}
		return Rate / trackEvery / at
	}
	return 0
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
