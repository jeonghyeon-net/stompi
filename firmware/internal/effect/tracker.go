package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/dsp"

// tracker follows the pitch of single notes from 30 to 1400 Hz. Every 4 ms it
// compares the last period with the one before, for every period that a note
// may have, by the normalized difference of YIN: A. de Cheveigné and
// H. Kawahara, "YIN, a fundamental frequency estimator for speech and music"
// (2002). Comparing no more than a period or so makes it know a note within
// about two periods.
type tracker struct {
	filter [2]dsp.SVF
	past   [2 * trackSize]float32
	at     int
	frames int
	hz     float32 // the note, which stays when it cannot tell
	sure   bool    // whether it hears a note now
	guess  float32 // the last reading, which the next must confirm
}

const (
	trackEvery = 8 // frames to one of its copy
	trackSize  = 512
	trackHop   = 24
	trackLong  = Rate / trackEvery / 30
	trackShort = Rate / trackEvery / 1400
)

func newTracker() tracker {
	t := tracker{hz: 220}
	t.filter[0].Tune(1300, 0.541)
	t.filter[1].Tune(1300, 1.307)
	return t
}

// next takes a frame and reports whether it has just looked.
func (t *tracker) next(x float32) bool {
	x, _, _ = t.filter[0].Process(x)
	x, _, _ = t.filter[1].Process(x)
	if t.frames++; t.frames%trackEvery != 0 {
		return false
	}
	t.at = (t.at + 1) % trackSize
	t.past[t.at], t.past[t.at+trackSize] = x, x
	if t.frames < trackHop*trackEvery {
		return false
	}
	t.frames = 0
	hz := t.look()
	if r := hz / t.guess; r > 0.97 && r < 1.03 {
		t.hz, t.sure = hz, true
	} else {
		t.sure = false
	}
	t.guess = max(hz, 1)
	return true
}

// unlike is how much the last frames differ from those lag before, against
// their energy: 0 for a period, 1 for noise.
func unlike(s []float32, lag, width int) float32 {
	a := s[len(s)-width:]
	b := s[len(s)-width-lag : len(s)-lag]
	var d, e float32
	for len(a) >= 4 && len(b) >= 4 {
		d0, d1, d2, d3 := a[0]-b[0], a[1]-b[1], a[2]-b[2], a[3]-b[3]
		d += d0*d0 + d1*d1 + d2*d2 + d3*d3
		e += a[0]*a[0] + a[1]*a[1] + a[2]*a[2] + a[3]*a[3]
		e += b[0]*b[0] + b[1]*b[1] + b[2]*b[2] + b[3]*b[3]
		a, b = a[4:], b[4:]
	}
	return d / (e + 1e-9)
}

func (t *tracker) look() float32 {
	s := t.past[t.at+1 : t.at+1+trackSize]
	var energy float32
	for _, v := range s[trackSize-trackLong:] {
		energy += v * v
	}
	if energy < 1e-6*trackLong { // -60 dB
		return 0
	}
	var d [trackLong + 2]float32
	// the bottom of a dip lies between frames
	bottom := func(lag int) (at, depth float32) {
		v := vertex(d[lag-1], d[lag], d[lag+1])
		return float32(lag) + v, d[lag] - 0.25*(d[lag-1]-d[lag+1])*v
	}
	least := float32(1)
	for lag := trackShort - 1; lag < len(d); lag++ {
		d[lag] = unlike(s, lag, max((lag+lag/4)&^3, 24))
		if i := lag - 1; i >= trackShort && d[i] <= d[i-1] && d[i] <= d[lag] {
			_, depth := bottom(i)
			if least = min(least, max(depth, 0)); least < 0.01 {
				break // no longer period can be much better
			}
		}
	}
	if least > 0.15 {
		return 0
	}
	for lag := trackShort; lag <= trackLong; lag++ {
		if d[lag] > d[lag-1] || d[lag] > d[lag+1] {
			continue
		}
		at, depth := bottom(lag)
		if depth > least+0.05+0.7/float32(lag*lag) {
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
			a, b, c := unlike(s, m-1, w), unlike(s, m, w), unlike(s, m+1, w)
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
func vertex(a, b, c float32) float32 {
	den := a - 2*b + c
	if den <= 0 {
		return 0
	}
	return min(max(0.5*(a-c)/den, -1), 1)
}
