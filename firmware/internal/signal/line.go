package signal

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/gentle"
)

// Track is a delay. A block begins with Next, or with Roll if the line has a clock. Then it is
// written and read in either order, so that a loop can hear what comes out before it knows
// what goes in, if the delay is longer than the block by 4 frames.
type Track struct {
	*ring
	speeds  []float32 // how far the line moves in each frame
	slowest float32
	start   int // the block's first frame, counted from the beginning
	frames  int // of the block
}

type ring struct {
	samples []float32 // whose first frames stand behind the end once more
	size    int
	written int // counted as start is
}

// NewTrack makes one that holds so many seconds.
func NewTrack(seconds float32) *Track {
	size := 2 * widest
	for size < int(seconds*Rate)+2*widest {
		size *= 2
	}
	return &Track{ring: &ring{gentle.Make[float32](size + 2*reach), size, size}, start: size}
}

// NewClocked makes a line that has moved at a speed until now, and holds so many seconds.
func NewClocked(seconds, speed float32) *Track {
	return NewTrack(seconds).Beside(speed)
}

// Beside makes a track with a clock of its own that hears what is written in this one.
func (l *Track) Beside(speed float32) *Track {
	beside := &Track{ring: l.ring, start: l.start, frames: l.frames, speeds: gentle.Make[float32](l.size)}
	for i := range beside.speeds {
		beside.speeds[i] = speed * (1.0 / Rate)
	}
	beside.slowest = beside.speeds[0] * 1e-3
	return beside
}

// Next begins a block.
func (l *Track) Next(frames int) {
	l.start += l.frames
	l.frames = frames
}

// Roll begins a block in which the line moves at a speed, in any unit a second.
func (l *Track) Roll(speed []float32) {
	l.Next(len(speed))
	speeds, start, slowest := l.speeds, l.start, l.slowest
	for i, v := range speed {
		if v *= 1.0 / Rate; !(v > slowest) || v > math.MaxFloat32 {
			v = slowest
		}
		speeds[(start+i)&(len(speeds)-1)] = v
	}
}

// Speed is how fast the line moves in a frame of the block, in the unit that Roll was given.
func (l *Track) Speed(frame int) float32 {
	return Rate * l.speeds[(l.start+frame)&(len(l.speeds)-1)]
}

// Write puts the block in, which has come so many frames late on its way here.
func (l *Track) Write(in []float32, late int) {
	for i, v := range in {
		if v-v != 0 {
			v = 0
		}
		at := (l.start + i - late) & (l.size - 1)
		l.samples[at] = v
		if at < 2*reach {
			l.samples[l.size+at] = v
		}
	}
	l.written = l.start + len(in) - late
}

// Read reads the block from so many seconds ago, 0.1 ms or more, and as many more as sway
// says for each frame, if there is one.
func (l *Track) Read(out []float32, seconds float32, sway []float32) {
	delay := float64(seconds) * Rate
	if sway == nil {
		for i := range out {
			out[i] = l.at(float64(l.start+i)-delay, 1)
		}
		return
	}
	sway = sway[:len(out)]
	for i, v := range sway {
		turn := sway[max(i, 1)-1] - sway[min(max(i, 1), len(sway)-1)]
		out[i] = l.at(float64(l.start+i)-delay-float64(v)*Rate, 1+turn*Rate)
	}
}

const (
	reach  = 4   // frames on each side that a frame between them is made of
	fine   = 128 // places between two frames
	widest = 16  // times as fast as it was written is a sound read without folding back
)

// row is what the 8 frames round a place count, and rows are those of all places from a frame to
// the next.
type (
	row  [2 * reach]float32
	rows [fine + 1]row
)

// between reads a place between frames. The error is least for all sounds up to 11.5 kHz, below
// -75 dB up to 9. climb is the way from 0 to 1 at a step that has as little above the rate as that.
var between, climb = func() (between, climb rows) {
	const band = 11500.0 / (Rate / 2)
	alike := func(frames float64) float64 {
		if frames == 0 {
			return 1
		}
		return math.Sin(math.Pi*band*frames) / (math.Pi * band * frames)
	}
	for place := range between {
		var all [2 * reach][2*reach + 1]float64
		for i := range all {
			for j := range all {
				all[i][j] = alike(float64(i - j))
			}
			all[i][i] += 1e-9
			all[i][2*reach] = alike(float64(i-reach) + float64(place)/fine)
		}
		for i := range all { // Gauss and Jordan
			for j := range all {
				if part := all[j][i] / all[i][i]; j != i {
					for k := i; k <= 2*reach; k++ {
						all[j][k] -= part * all[i][k]
					}
				}
			}
		}
		for i := range all {
			between[place][i] = float32(all[i][2*reach] / all[i][i])
		}
	}
	sum := float32(0)
	for i := range 2 * reach {
		for place := range fine {
			climb[place][i] = sum
			sum += (between[place][i] + between[place+1][i]) / (2 * fine)
		}
		climb[fine][i] = sum
	}
	for place := range climb {
		for i := range climb[place] {
			climb[place][i] /= sum
		}
	}
	return between, climb
}()

// at finds the rows before and behind a part of the way from a frame to the next.
func (r *rows) at(part float32) (before, behind *row, rest float32) {
	part *= fine
	place := min(uint(part), fine-1)
	return &r[place], &r[place+1], part - float32(place)
}

// at is the sound at a place between frames, for one who goes through it so many times as fast
// as it was written: what would come out above half the rate is left out.
func (l *Track) at(place float64, fast float32) float32 {
	if fast > 1.02 {
		return l.squeezed(place, min(fast, widest))
	}
	place = max(min(place, float64(l.written-1-reach)), float64(l.written-l.size+reach))
	whole := int(place)
	before, behind, rest := between.at(1 - float32(place-float64(whole)))
	past := (*row)(l.samples[(whole+1-reach)&(l.size-1):])
	return past[0]*(before[0]+rest*(behind[0]-before[0])) +
		past[1]*(before[1]+rest*(behind[1]-before[1])) +
		past[2]*(before[2]+rest*(behind[2]-before[2])) +
		past[3]*(before[3]+rest*(behind[3]-before[3])) +
		past[4]*(before[4]+rest*(behind[4]-before[4])) +
		past[5]*(before[5]+rest*(behind[5]-before[5])) +
		past[6]*(before[6]+rest*(behind[6]-before[6])) +
		past[7]*(before[7]+rest*(behind[7]-before[7]))
}

// along is between as one curve, for steps that are not whole frames: values, and the way to the
// next one in 65536 parts.
var along = func() (along [2 * reach * fine][2]float32) {
	for i := range along {
		from := between[i%fine][i/fine]
		along[i] = [2]float32{from, (between[i%fine+1][i/fine] - from) / (1 << 16)}
	}
	return along
}()

func (l *Track) squeezed(place float64, fast float32) float32 {
	const whole = 1 << 16 // of a step of the curve, so that all is counted in whole numbers
	side := float64(reach * fast)
	place = max(min(place, float64(l.written-1)-side), float64(l.written-l.size)+side)
	first := int(place-side) + 1
	step := uint32(fine * whole / fast)
	at := uint32(max(0, (float32(float64(first)-place)+reach*fast)*(fine*whole/fast)))
	sum, all, mask := float32(0), float32(0), l.size-1
	samples := l.samples[:mask+1]
	for ; at < 2*reach*fine*whole; at += step {
		i := at / whole % (2 * reach * fine)
		part := along[i][0] + float32(int32(at%whole))*along[i][1]
		sum += part * samples[first&mask]
		all += part
		first++
	}
	return sum / all
}

// Head hears a line that has a clock where a sound is after the line has moved a distance: a
// head on a tape, or the end of a chip.
type Head struct {
	Distance float32
	// Holds is set for a chip or a converter, which takes a value each time the line has moved
	// by 1 and holds it until the next. One by one they are only made if there are fewer than frames.
	Holds bool
	Left  float32 // what each value leaves of itself to the next one
	Grain float32 // the step between two values that a converter tells apart, or 0
	// Slowest is the speed below which the line has more values instead of slower ones, or 0.
	Slowest float32

	from    int     // a frame that was written before the place where the head is
	walked  float64 // how far the line has moved since: exact, as the speeds are short numbers
	phase   float32 // of a value
	value   float32
	missing [2 * reach]float32 // of the last steps, in the frames to come
	at      int
	holding int // frames for which the values have been made one by one
	past    [2]float32
}

const settled = 32 // frames from one way of reading to the other

// Play reads the block.
func (h *Head) Play(l *Track, out []float32) {
	mask := len(l.speeds) - 1
	if h.from == 0 {
		speed := l.speeds[(l.start-1)&mask]
		frames := int(h.Distance / speed)
		h.from, h.walked = l.start-1-frames, float64(frames)*float64(speed)
	}
	for i := range out {
		speed := l.speeds[(l.start+i)&mask]
		pace := max(speed, h.Slowest*(1.0/Rate))
		h.walked += float64(speed)
		if !h.Holds {
			out[i] = l.at(h.place(l, float64(h.Distance), speed))
			continue
		}
		if pace < 1 && h.holding == settled {
			out[i] = h.stairs(l, speed, pace)
			continue
		}
		way := -1
		if pace < 1 {
			way = 1
		}
		h.holding = max(0, min(h.holding+way, settled))
		sound := h.smooth(l, speed, pace)
		if h.holding > 0 {
			// what smooth remembers is old when it begins again: its first two frames do not count
			part := max(0, min(float32(h.holding-settled/2)*(1.0/(settled/2-2)), 1))
			sound += part * (h.stairs(l, speed, pace) - sound)
		}
		out[i] = sound
	}
}

// place finds the frame that is so far away, and how many times as fast as then the line moves now.
func (h *Head) place(l *Track, distance float64, speed float32) (place float64, fast float32) {
	mask := len(l.speeds) - 1
	first := l.start - l.size + 2*reach*widest
	for h.walked < distance && h.from > first {
		h.walked += float64(l.speeds[h.from&mask])
		h.from--
	}
	next := l.speeds[(h.from+1)&mask]
	for h.walked-float64(next) >= distance || h.from < first {
		h.walked -= float64(next)
		h.from++
		next = l.speeds[(h.from+1)&mask]
	}
	return float64(h.from) + max(0, h.walked-distance)/float64(next), speed / next
}

// smooth is what is left of values that follow each other faster than the frames: each is
// held for its time, and leaves a part to the next.
func (h *Head) smooth(l *Track, speed, pace float32) float32 {
	kept := 1 - h.Left
	place, fast := h.place(l, float64(h.Distance+(0.5+h.Left/kept-pace)*speed/pace), speed)
	next := h.round(l.at(place, fast))
	loss := (1.0/24 + 0.5*h.Left/(kept*kept)) / max(1, pace*pace)
	sound := h.past[0] + loss*(next-2*h.past[0]+h.past[1])
	h.past = [2]float32{next, h.past[0]}
	return sound
}

func (h *Head) stairs(l *Track, speed, pace float32) float32 {
	for h.phase += pace; h.phase >= 1; {
		h.phase--
		place, _ := h.place(l, float64(h.Distance+(h.phase-reach*pace)*speed/pace), speed)
		value := h.round(l.at(place, 1))
		value += h.Left * (h.value - value)
		step := value - h.value
		h.value = value
		before, behind, rest := climb.at(min(h.phase/pace, 1))
		for i := range before {
			h.missing[(h.at+i)&(2*reach-1)] += step * (before[i] + rest*(behind[i]-before[i]) - 1)
		}
	}
	at := h.at & (2*reach - 1)
	sound := h.value + h.missing[at]
	h.missing[at] = 0
	h.at++
	return sound
}

func (h *Head) round(value float32) float32 {
	if h.Grain == 0 {
		return value
	}
	return h.Grain * float32(math.RoundToEven(float64(value/h.Grain)))
}
