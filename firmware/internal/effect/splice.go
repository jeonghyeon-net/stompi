package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/dsp"
)

// A tape and its heads change the pitch of whole chords. A head reads the tape
// faster or slower than it is written. Before it runs out it jumps by the
// time after which the sound is most like itself, two periods of a chord or
// so, and fades over in a few milliseconds; between the jumps nothing touches
// the sound. The search is that of WSOLA: W. Verhelst, "Overlap-add methods for
// time-scaling of speech" (2000). When a string is picked the heads
// jump to the newest sound, where the pick hides it, so that the attack comes
// within a few milliseconds and only once.
const (
	tapeSize  = 4096             // frames
	coarse    = 8                // frames to one of the copy on which a search begins
	farthest  = Rate * 36 / 1000 // the longest jump
	compared  = Rate * 15 / 1000 // how much sound a search compares
	jumpFade  = Rate / 125
	onsetFade = Rate / 400
	nearest   = 3 // frames ago that a head may read
)

type pitchTape struct {
	picks
	frames [2 * tapeSize]float32 // twice, so that any stretch is in one piece
	small  [2 * tapeSize / coarse]float32
	at     int
	sum    float32
	low    [2]dsp.SVF
}

func newPitchTape() pitchTape {
	var t pitchTape
	t.tune(1)
	return t
}

// tune takes away what a head at a ratio would push past half the rate.
func (t *pitchTape) tune(ratio float32) {
	hz := 21000 / max(ratio, 1)
	t.low[0].Tune(hz, 0.541)
	t.low[1].Tune(hz, 1.307)
}

func (t *pitchTape) write(x float32) {
	t.picks.next(x)
	x, _, _ = t.low[0].Process(x)
	x, _, _ = t.low[1].Process(x)
	t.at = (t.at + 1) % tapeSize
	t.frames[t.at], t.frames[t.at+tapeSize] = x, x
	t.sum += x
	if t.at%coarse == coarse-1 {
		i := t.at / coarse
		t.small[i], t.small[i+tapeSize/coarse] = t.sum, t.sum
		t.sum = 0
	}
}

// picks tells when a string is picked: the highs are all at once much louder
// than they were.
type picks struct {
	last       float32
	fast, slow float32 // the power of the highs, now and lately
	since      int     // frames since a pick
	onsets     int     // how many there were
}

func (p *picks) next(x float32) {
	d := x - p.last
	p.last = x
	p.fast += 0.03 * (d*d - p.fast)
	p.slow += 0.00125 * (p.fast - p.slow)
	if p.since++; (p.since > Rate/25 || p.onsets == 0) && p.fast > 6*p.slow+1e-9 {
		p.since = 0
		p.onsets++
	}
}

// read returns the sound from frames ago, by a cubic Hermite curve.
func (t *pitchTape) read(frames float32) float32 {
	n := int(frames)
	f := frames - float32(n)
	i := t.at + tapeSize - n - 2
	s := t.frames[i : i+4 : i+4]
	y0, y1, y2, y3 := s[3], s[2], s[1], s[0]
	c1 := 0.5 * (y2 - y0)
	c2 := y0 - 2.5*y1 + 2*y2 - 0.5*y3
	c3 := 0.5*(y3-y0) + 1.5*(y1-y2)
	return ((c3*f+c2)*f+c1)*f + y1
}

// pitchHead plays a tape at another pitch.
type pitchHead struct {
	at, old float32 // how many frames ago it reads, and would have without the jump
	t, step float32 // of the fade from old to at, while step is not 0
	alike   float32 // how alike the two sound
	reach   float32 // how far a slow head falls behind before it jumps
	onsets  int
}

func (h *pitchHead) next(t *pitchTape, ratio float32) float32 {
	drift := 1 - ratio
	h.at += drift
	if h.step == 0 {
		if h.onsets != t.onsets {
			h.onsets = t.onsets
			h.pick(t, drift)
		} else if drift < 0 {
			h.up(t, drift)
		} else if h.at > nearest+h.reach {
			h.down(t, drift)
		}
	}
	h.at = min(max(h.at, 1), tapeSize-8)
	y := t.read(h.at)
	if h.step == 0 {
		return y
	}
	h.old = min(max(h.old+drift, 1), tapeSize-8)
	g := curve(h.t)
	// the sum is as loud as either, however alike the two are
	y = (g*y + (1-g)*t.read(h.old)) / float32(math.Sqrt(float64(1-2*g*(1-g)*(1-h.alike))))
	if h.t += h.step; h.t >= 1 {
		h.step = 0
	}
	return y
}

func (h *pitchHead) jump(to, alike, frames float32) {
	h.old, h.at, h.alike, h.t, h.step = h.at, to, alike, 0, 1/frames
}

// runway is how many frames a fast head has to stay behind for a fade.
func runway(drift float32) (frames, fade float32) {
	fade = min(jumpFade, jumpFade/-drift)
	return nearest - drift*fade, fade
}

// pick goes to a string just picked.
func (h *pitchHead) pick(t *pitchTape, drift float32) {
	to := float32(nearest + Rate/1000)
	if drift < 0 {
		least, _ := runway(drift)
		to = least + Rate/250
	}
	h.reach = Rate / 250
	if h.at > to+Rate/500 {
		h.jump(to, 0, onsetFade)
	}
}

func (h *pitchHead) up(t *pitchTape, drift float32) {
	least, fade := runway(drift)
	if h.at >= least {
		return
	}
	// not back past a pick, which would sound twice
	n := int(max(least, Rate/500))
	back, alike := t.search(int(h.at), int(h.at), n, min(max(t.since-n, n), farthest))
	h.jump(h.at+back, alike, fade)
}

func (h *pitchHead) down(t *pitchTape, drift float32) {
	// it falls further behind during the fade, which the jump must make up for
	short := max(Rate/500, 1.5*drift*jumpFade, h.at-farthest)
	if h.at < nearest+short+2*coarse {
		return
	}
	back, alike := t.search(int(h.at), 0, nearest-int(h.at), -int(short))
	if h.reach < farthest && (alike < 0.99 || back < nearest+coarse-h.at) {
		h.reach += Rate / 200 // a longer jump may fit better
		return
	}
	h.reach = min(max(-back+2*coarse, Rate/250), farthest)
	h.jump(h.at+back, alike, jumpFade)
}

// search finds the jump, from least to most frames back, after which the sound
// is most like that of at frames ago and up to ahead later.
func (t *pitchTape) search(at, ahead, least, most int) (back, alike float32) {
	end := max(at-min(ahead, compared), 0)
	const n = compared / coarse
	i := (t.at+1)/coarse + tapeSize/coarse - end/coarse
	here := t.small[i-n : i]
	best, top := 0, float32(-2)
	for lag := least / coarse; lag <= most/coarse; lag++ {
		if c := likeness(here, t.small[i-n-lag:i-lag], 1); c > top {
			best, top = lag*coarse, c
		}
	}
	// then between frames around it
	i = t.at + tapeSize + 1 - end
	stretch := t.frames[i-compared : i]
	from := min(max(best-coarse, least), most-2*coarse)
	var c [2*coarse + 1]float32
	k := 0
	for j := range c {
		c[j] = likeness(stretch, t.frames[i-compared-from-j:i-from-j], 4)
		if c[j] > c[k] {
			k = j
		}
	}
	back = float32(from + k)
	if k > 0 && k < 2*coarse {
		back += vertex(-c[k-1], -c[k], -c[k+1])
	}
	return back, max(c[k], 0)
}

// likeness is the correlation of two stretches, from -1 to 1, by every step
// frames.
func likeness(a, b []float32, step int) float32 {
	b = b[:len(a)]
	var c, d, e float32
	for i := 0; i+3*step < len(a); i += 4 * step { // four at once, which is quicker
		v0, v1, v2, v3 := a[i], a[i+step], a[i+2*step], a[i+3*step]
		w0, w1, w2, w3 := b[i], b[i+step], b[i+2*step], b[i+3*step]
		c += v0*w0 + v1*w1 + v2*w2 + v3*w3
		d += v0*v0 + v1*v1 + v2*v2 + v3*v3
		e += w0*w0 + w1*w1 + w2*w2 + w3*w3
	}
	return c / (float32(math.Sqrt(float64(d)*float64(e))) + 1e-9)
}

// ratio returns how much faster a sound plays that is semitones higher.
func ratio(semitones float32) float32 { return dsp.Exp2(semitones / 12) }

// settle is how far a value that moves once a block goes towards its target,
// for a part of the way a frame, so that the size of a block does not matter.
func settle(part float32, frames int) float32 {
	return 1 - dsp.Exp2(-1.4427*part*float32(frames)) // e to the power of -part*frames
}
