package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "limiter", Title: "Limiter", Group: "dynamics",
		About: "Presses everything flat against a ceiling that nothing goes over",
		New:   func() Block { return linked(newLimiter()) },
		Parameters: []Parameter{
			{Name: "drive", Title: "Drive", Unit: "dB", Min: 0, Max: 36, Default: 28},
			{Name: "ceiling", Title: "Ceiling", Unit: "dB", Min: -30, Max: -1, Default: -19},
			{Name: "release", Title: "Release", Unit: "ms", Min: 0.5, Max: 1000, Default: 10, Log: true},
			switchKnob("lows", "Clean lows", 1, "Off", "On"),
		}})
}

// ahead is how far the limiter looks ahead, and so how late the sound is: 0.33 ms.
const ahead = 16

// limiter is the open one of F. Adriaensen and R. Gareus (GPL-3.0-or-later). One gain is what
// the peaks need. The other is what the lows need, held for longer than their waves, so that
// it does not bend them. The lower of the two counts. Two things are ours: that the second one
// may be left out, which makes a short release growl, and that it looks ahead only a quarter
// as far.
type limiter struct {
	drive, push, ceiling, top, clean ease
	player                           player
	peaks, lows                      least
	low                              [2]float32
	loudest                          float32
	count                            int
	peak, bottom, free               float32
	last, height                     float32 // the drive and the ceiling, a frame ago
	delay                            [2][ahead]float32
	at                               [2]int
}

func newLimiter() *limiter {
	return &limiter{player: player{wait: Rate / 4, deep: 16}, peaks: newLeast(ahead/piece + 1), lows: newLeast(12), peak: 1, bottom: 1, free: 1, last: 1, height: 1}
}

// piece is how many frames are looked at in one go. Every block has some of them.
const piece = 8

func (l *limiter) gains(gains, left, right, knobs []float32) {
	const (
		quick = 10.0 / ahead
		slow  = 10.0 / 512
	)
	ceiling, release := signal.Gain(knobs[1]), 1000/(knobs[2]*Rate)
	for from := 0; from < len(gains); from += piece {
		to := min(from+piece, len(gains))
		l.look(left[from:to], right[from:to])
		for i := from; i < to; i++ {
			// The gain is the drive, or less where the ceiling asks for it. What is held is how
			// loud the guitar is, so that turning the two is no new peak at every wave.
			drive := signal.Gain(l.push.next(l.drive.next(knobs[0])))
			drive = 1 + (drive-1)*l.player.next(sane(left[i]), sane(right[i])) // ours, for rest
			ceiling := l.top.next(l.ceiling.next(ceiling))
			peak, bottom := min(drive, ceiling*l.peaks.now), min(drive, ceiling*l.lows.now)
			// what holds the gain, the drive or the ceiling, takes it along as it is turned
			more, higher := drive/l.last, ceiling/l.height
			for _, gain := range [...]*float32{&l.peak, &l.bottom, &l.free} {
				if *gain > 0.98*l.last {
					*gain *= more
				} else {
					*gain *= higher
				}
			}
			l.last, l.height = drive, ceiling
			l.peak += quick * (peak - l.peak)
			l.bottom += slow * (bottom - l.bottom)
			need, pace := blend(l.peak, min(l.peak, l.bottom), l.clean.next(knobs[3])), release
			if need < l.free {
				pace = quick
			}
			l.free += pace * (need - l.free)
			gains[i] = l.free
		}
	}
}

// look finds how much a piece can be raised.
func (l *limiter) look(left, right []float32) {
	const dull, silence = 6.28 * 500 / Rate, 1e-6
	loud := float32(silence)
	for i := range left {
		a, b := sane(left[i]), sane(right[i])
		loud = max(loud, louder(a, b))
		l.low[0] += dull * (a - l.low[0])
		l.low[1] += dull * (b - l.low[1])
		l.loudest = max(l.loudest, louder(l.low[0], l.low[1]))
	}
	l.peaks.add(1 / loud)
	if l.count++; l.count == 8 {
		l.lows.add(1 / max(l.loudest, silence))
		l.count, l.loudest = 0, 0
	}
}

func (l *limiter) voice(side int, samples, gains, _ []float32) {
	delay, at := &l.delay[side], l.at[side]
	for i, v := range samples {
		samples[i], delay[at] = delay[at]*gains[i], sane(v)
		at = (at + 1) % ahead
	}
	l.at[side] = at
}

// sane is a frame, or nothing if it is no number.
func sane(sample float32) float32 {
	if sample*sample < 1e12 {
		return sample
	}
	return 0
}

// least is the lowest of the last values.
type least struct {
	now      float32
	values   []float32
	at, left int
}

func newLeast(count int) least {
	l := least{now: math.MaxFloat32, values: make([]float32, count), left: count}
	for i := range l.values {
		l.values[i] = l.now
	}
	return l
}

func (l *least) add(value float32) {
	l.values[l.at] = value
	l.at = (l.at + 1) % len(l.values)
	if l.left--; value <= l.now {
		l.now, l.left = value, len(l.values)
	} else if l.left == 0 {
		l.now = value
		for i := range l.values { // from the oldest
			if v := l.values[(l.at+i)%len(l.values)]; v <= l.now {
				l.now, l.left = v, i+1
			}
		}
	}
}
