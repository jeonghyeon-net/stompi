package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// A tape and its heads change the pitch of whole chords. A head reads the tape
// faster or slower than it is written. Before it runs out it jumps by the
// time after which the sound is most like itself, two periods of a chord or
// so, and fades over in a few milliseconds; between the jumps nothing touches
// the sound. The search is that of WSOLA: W. Verhelst, "Overlap-add methods for
// time-scaling of speech" (2000). When a string is picked the heads
// jump to the newest sound, where the pick hides it, so that the attack comes
// within a few milliseconds and only once. One string sounds perfect this way.
// The strings of a chord have no period in common, so a pitchVoice goes over to
// their partials where a head would have to jump.
const (
	tapeSize  = 4096             // frames
	coarse    = 8                // frames to one of the copy on which a search begins
	farthest  = Rate * 50 / 1000 // the longest jump
	compared  = Rate * 15 / 1000 // how much sound a search compares
	jumpFade  = Rate / 80
	fastFade  = Rate / 125 // at an octave up, where a head runs out sooner
	onsetFade = Rate / 400
	nearest   = 3 // frames ago that a head may read
)

type pitchTape struct {
	picks
	frames [2 * tapeSize]float32 // twice, so that any stretch is in one piece
	small  [2 * tapeSize / coarse]float32
	at     int
	sum    float32
	low    [2]signal.StateVariable

	partials *signal.Partials // for chords, if any
	gathered [signal.Stretch]float32
	count    int // of those
}

func newPitchTape() pitchTape {
	var tape pitchTape
	tape.tune(1)
	return tape
}

// tune takes away what a head at a ratio would push past half the rate.
func (t *pitchTape) tune(ratio float32) {
	frequency := 21000 / max(ratio, 1)
	t.low[0].Tune(frequency, 0.541)
	t.low[1].Tune(frequency, 1.307)
}

func (t *pitchTape) write(sample float32) {
	t.next(sample)
	sample, _, _ = t.low[0].Process(sample)
	sample, _, _ = t.low[1].Process(sample)
	t.at = (t.at + 1) % tapeSize
	t.frames[t.at], t.frames[t.at+tapeSize] = sample, sample
	t.sum += sample
	if t.partials != nil {
		t.gathered[t.count] = sample
		if t.count++; t.count == len(t.gathered) {
			t.count = 0
			t.partials.Listen(&t.gathered)
		}
	}
	if t.at%coarse == coarse-1 {
		i := t.at / coarse
		t.small[i], t.small[i+tapeSize/coarse] = t.sum, t.sum
		t.sum = 0
	}
}

// picks tells when a string is picked: the highs are all at once much louder
// than they were. What they were stays at its tops for a while, since strings
// that beat against each other come and go too, and next to the whole sound a
// pick is never as faint as a finger that rubs a string.
type picks struct {
	last       float32
	fast, slow float32 // the power of the highs, now and lately
	whole      float32 // the power of everything
	lately     float32 // and the most that it was, forgotten in a while
	since      int     // frames since a string was last hit
	gap        int     // and since that counted as a pick
	onsets     int     // how many there were
}

func (p *picks) next(sample float32) {
	d := sample - p.last
	p.last = sample
	p.fast += 0.03 * (d*d - p.fast)
	p.whole += 0.003 * (sample*sample - p.whole)
	p.lately = max(p.whole, p.lately*(1-0.0003))
	p.since++
	p.gap++
	if p.fast > 4*p.slow+1e-9 && p.fast > 0.0035*p.whole {
		p.since = 0
		if p.gap > Rate/25 || p.onsets == 0 {
			p.gap = 0
			p.onsets++
		}
	}
	pace := float32(0.0003)
	if p.fast > p.slow {
		pace = 0.00125
	}
	p.slow += pace * (p.fast - p.slow)
}

// read returns the sound from frames ago, by a cubic Hermite curve.
func (t *pitchTape) read(frames float32) float32 {
	n := int(frames)
	part := frames - float32(n)
	i := t.at + tapeSize - n - 2
	around := t.frames[i : i+4 : i+4]
	y0, y1, y2, y3 := around[3], around[2], around[1], around[0]
	c1 := 0.5 * (y2 - y0)
	c2 := y0 - 2.5*y1 + 2*y2 - 0.5*y3
	c3 := 0.5*(y3-y0) + 1.5*(y1-y2)
	return ((c3*part+c2)*part+c1)*part + y1
}

// pitchHead plays a tape at another pitch.
type pitchHead struct {
	at, old    float32 // how many frames ago it reads, and would have without the jump
	part, step float32 // of the fade from old to at, while step is not 0
	alike      float32 // how alike the two sound
	reach      float32 // how far a slow head falls behind before it jumps
	onsets     int
	spent      bool // it would have to jump to where the sound is not alike
}

func (h *pitchHead) next(tape *pitchTape, ratio float32) float32 {
	drift := 1 - ratio
	h.at += drift
	if h.step == 0 {
		if h.onsets != tape.onsets {
			h.onsets = tape.onsets
			h.spent = false
			h.pick(tape, drift)
		} else if h.spent {
			// it runs on for as long as it is still heard
		} else if drift < 0 {
			h.up(tape, drift)
		} else if h.at > nearest+h.reach {
			h.down(tape, drift)
		}
	}
	h.at = min(max(h.at, 1), tapeSize-8)
	output := tape.read(h.at)
	if h.step == 0 {
		return output
	}
	h.old = min(max(h.old+drift, 1), tapeSize-8)
	g := curve(h.part)
	// the sum is as loud as either, however alike the two are
	output = (g*output + (1-g)*tape.read(h.old)) / float32(math.Sqrt(float64(1-2*g*(1-g)*(1-h.alike))))
	if h.part += h.step; h.part >= 1 {
		h.step = 0
	}
	return output
}

func (h *pitchHead) jump(to, alike, frames float32) {
	h.old, h.at, h.alike, h.part, h.step = h.at, to, alike, 0, 1/frames
}

// runway is how many frames a fast head has to stay behind for a fade.
func runway(drift float32) (frames, fade float32) {
	fade = min(jumpFade, fastFade/-drift)
	return nearest - drift*fade, fade
}

// pick goes to a string just picked.
func (h *pitchHead) pick(tape *pitchTape, drift float32) {
	to := float32(nearest + Rate*7/10000)
	if drift < 0 {
		least, _ := runway(drift)
		to = least + Rate/250
	}
	h.reach = Rate / 250
	if h.at > to+Rate/1000 {
		h.jump(to, 0, onsetFade)
	}
}

func (h *pitchHead) up(tape *pitchTape, drift float32) {
	least, fade := runway(drift)
	settled := tape.settled()
	if settled {
		least -= signal.Stretch * drift
	}
	if h.at >= least {
		return
	}
	// not back past a pick, which would sound twice
	n := int(max(least, Rate/500))
	back, alike := tape.search(int(h.at), int(h.at), n, min(max(tape.since-n, n), farthest))
	if h.spent = settled && alike < same; !h.spent {
		h.jump(h.at+back, alike, fade)
	}
}

func (h *pitchHead) down(tape *pitchTape, drift float32) {
	// it falls further behind during the fade, which the jump must make up for
	short := max(Rate/500, 1.5*drift*jumpFade, h.at-farthest)
	if h.at < nearest+short+2*coarse {
		return
	}
	back, alike := tape.search(int(h.at), 0, nearest-int(h.at), -int(short))
	if h.reach < farthest && (alike < same || back < nearest+coarse-h.at) {
		h.reach = max(h.reach+Rate/200, h.at-nearest) // a longer jump may fit better
		return
	}
	h.reach = min(max(-back+2*coarse, Rate/250), farthest)
	if h.spent = tape.settled() && alike < same; !h.spent {
		h.jump(h.at+back, alike, jumpFade)
	}
}

// search finds the jump, from least to most frames back, after which the sound
// is most like that of at frames ago and up to ahead later.
func (t *pitchTape) search(at, ahead, least, most int) (back, alike float32) {
	end := max(at-min(ahead, compared), 0)
	const count = compared / coarse &^ 3
	index := (t.at+1)/coarse + tapeSize/coarse - end/coarse
	index -= compared/coarse - count
	var room [(tapeSize + farthest) / coarse]float32
	all := room[:most/coarse-least/coarse+1]
	likeness(all, t.small[index-count:index], t.small[:index-least/coarse], 1)
	best := (least/coarse + loudest(all)) * coarse
	// then between frames around it
	index = t.at + tapeSize + 1 - end
	from := min(max(best-coarse, least), most-2*coarse)
	var few [compared / 4]float32
	for j := range few {
		few[j] = t.frames[index-compared+4*j]
	}
	around := room[:2*coarse+1]
	likeness(around, few[:], t.frames[:index-from], 4)
	place := loudest(around)
	back = float32(from + place)
	if place > 0 && place < 2*coarse {
		back += vertex(-around[place-1], -around[place], -around[place+1])
	}
	return back, max(around[place], 0)
}

// likeness puts in out the correlation, from -1 to 1, of a sound with the end of
// the past, then with what lies a frame earlier, and so on. The past goes on by
// step frames for each of the sound.
func likeness(out, sound, past []float32, step int) {
	var size float32
	for _, v := range sound {
		size += v * v
	}
	past = past[len(past)-len(sound)*step-len(out)-signal.Lags:]
	at := len(out) + 1
	for len(out) > 0 {
		var products, squares [signal.Lags]float32
		signal.Correlate(&products, &squares, sound, past[at:], step)
		count := min(len(out), signal.Lags)
		for i := range count {
			lag := signal.Lags - 1 - i
			out[i] = products[lag] / (float32(math.Sqrt(float64(size*squares[lag]))) + 1e-9)
		}
		out, at = out[count:], at-count
	}
}

// loudest returns where the greatest of the values is.
func loudest(samples []float32) (at int) {
	for i, v := range samples {
		if v > samples[at] {
			at = i
		}
	}
	return at
}

// even returns the gains of the wet and the dry sound for a mix in percent. Two
// pitches are never alike, so together they are as loud at every mix.
func even(percent float32) (wet, dry float32) {
	return float32(math.Sqrt(float64(percent / 100))), float32(math.Sqrt(float64(1 - percent/100)))
}

// ratio returns how much faster a sound plays that is semitones higher.
func ratio(semitones float32) float32 { return signal.Exp2(semitones / 12) }

// settle is how far a value that moves once a block goes towards its target,
// for a part of the way a frame, so that the size of a block does not matter.
func settle(part float32, frames int) float32 {
	return 1 - signal.Exp2(-1.4427*part*float32(frames)) // e to the power of -part*frames
}
