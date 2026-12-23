package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// metronome is what a looper counts with. The engine adds it behind everything that a looper hears.
type metronome struct {
	beat  int
	count int // of those that begin in this block
	next  [4]struct {
		frame int
		one   bool
	}
	age int
	one bool
}

const clickFrames = Rate / 50

// tick notes a click when a beat begins.
func (k *Looper) tick() {
	at, beat, needs := 0.0, float64(k.beat), ClickCount
	switch k.mode {
	case LooperCounting:
		at = float64(k.now - k.due)
	case LooperRecording:
		at, needs = float64(k.now-k.origin+k.shift), ClickRecord
		if k.beats == 0 && (k.shift == 0 || k.current.Start != StartCounted) {
			return
		}
	case LooperPlaying, LooperOverdubbing:
		if needs = ClickAlways; k.beats == 0 {
			return
		}
		at, beat = float64(k.cell)+float64(k.part), float64(k.length)/float64(k.beats)
	default:
		return
	}
	number := int(math.Floor((at + 0.75) / beat))
	if number == k.click.beat || k.mode == LooperRecording && k.beats > 0 && number >= k.beats {
		return
	}
	k.click.beat = number
	if k.current.Click >= needs && k.click.count < len(k.click.next) {
		next := &k.click.next[k.click.count]
		next.frame, next.one = k.now, number%k.current.bar() == 0
		k.click.count++
	}
}

// addClick adds the clicks of the block that just went through the looper.
func (k *Looper) addClick(left, right []float32) {
	click := &k.click
	if click.count == 0 && click.age == 0 {
		return
	}
	gain, first := 0.5*signal.Gain(k.current.Loudness), k.now-len(left)
	for i := range left {
		for _, next := range click.next[:click.count] {
			if next.frame == first+i {
				click.age, click.one = 1, next.one
			}
		}
		if click.age == 0 {
			continue
		}
		frequency := 1000.0
		if click.one {
			frequency = 1500
		}
		part := float32(click.age-1) / clickFrames
		sound := gain * (1 - part) * signal.Exp2(-6*part) * float32(math.Sin(2*math.Pi*frequency*float64(click.age-1)/Rate))
		left[i] += sound
		right[i] += sound
		if click.age++; click.age > clickFrames {
			click.age = 0
		}
	}
	click.count = 0
}

// attack hears where somebody begins to play. It keeps how loud the guitar was of late.
type attack struct {
	listens bool
	heard   int // the frame, until the looper takes it
	peaks   [256]float32
	at      int
	frames  int
	peak    float32
}

const (
	attackFrames = 16 // to one of the peaks
	attackBack   = 60 * Rate / 1000 / attackFrames
	attackRise   = 10 * Rate / 1000 / attackFrames
)

func (a *attack) of(ago int) float32 { return a.peaks[(a.at-ago+2*len(a.peaks))%len(a.peaks)] }

// Hear listens to the guitar before the effects, in the audio loop.
func (k *Looper) hear(guitar []float32, frame int) {
	a := &k.ear
	limit := signal.Gain(k.settings.Load().Threshold)
	for i, v := range guitar {
		v = max(v, -v)
		a.peak = max(a.peak, v)
		if a.listens && v > limit && a.rises(v) {
			a.listens = false
			a.heard = max(frame+i-a.back(limit), 1)
		}
		if a.frames++; a.frames == attackFrames {
			a.at = (a.at + 1) % len(a.peaks)
			a.peaks[a.at], a.peak, a.frames = a.peak, 0, 0
		}
	}
}

// rises tells a new note from one that rings on.
func (a *attack) rises(peak float32) bool {
	before := float32(0)
	for ago := attackRise; ago < attackBack; ago++ {
		before = max(before, a.of(ago))
	}
	return peak > 2*before
}

// back is how many frames ago the note rose from the noise, and a little more.
func (a *attack) back(limit float32) int {
	quiet := limit
	for ago := range attackBack {
		quiet = min(quiet, a.of(ago))
	}
	ago := 0
	for ago < attackBack && a.of(ago) > max(limit/8, 1.5*quiet) {
		ago++
	}
	return a.frames + ago*attackFrames + quick
}
