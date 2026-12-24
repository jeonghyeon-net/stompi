package signal

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/gentle"
)

// Track is a delay. A block begins with Next, or with Roll if the line has a clock. Then it is
// written and read in either order, so that a loop can hear what comes out before it knows
// what goes in, if the delay is longer than the block by 4 frames.
type Track struct {
	samples []float32
	speeds  []float32 // how far the line moves in each frame
	slowest float32
	start   int // the block's first frame, counted from the beginning
	frames  int // of the block
	written int
}

// NewTrack makes one that holds so many seconds.
func NewTrack(seconds float32) *Track {
	size := 2 * widest
	for size < int(seconds*Rate)+2*widest {
		size *= 2
	}
	return &Track{samples: gentle.Make[float32](size)}
}

// NewClocked makes a line that has moved at a speed until now, and holds so many seconds.
func NewClocked(seconds, speed float32) *Track {
	line := NewTrack(seconds)
	line.speeds = gentle.Make[float32](len(line.samples))
	for i := range line.speeds {
		line.speeds[i] = speed * (1.0 / Rate)
	}
	line.slowest = line.speeds[0] * 1e-3
	return line
}

// Next begins a block.
func (l *Track) Next(frames int) {
	l.start += l.frames
	l.frames = frames
}

// Roll begins a block in which the line moves at a speed, in any unit a second.
func (l *Track) Roll(speed []float32) {
	l.Next(len(speed))
	for i, v := range speed {
		if v *= 1.0 / Rate; !(v > l.slowest) || v > math.MaxFloat32 {
			v = l.slowest
		}
		l.speeds[(l.start+i)&(len(l.speeds)-1)] = v
	}
}

// Write puts the block in, which has come so many frames late on its way here.
func (l *Track) Write(in []float32, late int) {
	for i, v := range in {
		if v-v != 0 {
			v = 0
		}
		l.samples[(l.start+i-late)&(len(l.samples)-1)] = v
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

// between is what a frame counts at each distance, from -reach to reach. The error is least
// for all sounds up to 11.5 kHz, below -75 dB up to 9.
// climb is the way from 0 to 1 at a step that has as little above the rate as that.
var between, climb = func() (between, climb [2*reach*fine + 2]float32) {
	const band = 11500.0 / (Rate / 2)
	alike := func(frames float64) float64 {
		if frames == 0 {
			return 1
		}
		return math.Sin(math.Pi*band*frames) / (math.Pi * band * frames)
	}
	for place := range fine {
		var rows [2 * reach][2*reach + 1]float64
		for i := range rows {
			for j := range rows {
				rows[i][j] = alike(float64(i - j))
			}
			rows[i][i] += 1e-9
			rows[i][2*reach] = alike(float64(i-reach) + float64(place)/fine)
		}
		for i := range rows { // Gauss and Jordan
			for j := range rows {
				if part := rows[j][i] / rows[i][i]; j != i {
					for k := i; k <= 2*reach; k++ {
						rows[j][k] -= part * rows[i][k]
					}
				}
			}
		}
		for i := range rows {
			between[i*fine+place] = float32(rows[i][2*reach] / rows[i][i])
		}
	}
	sum := 0.0
	for i := range 2 * reach * fine {
		climb[i] = float32(sum)
		sum += float64(between[i]+between[i+1]) / (2 * fine)
	}
	for i := range climb {
		climb[i] /= float32(sum)
	}
	climb[2*reach*fine], climb[2*reach*fine+1] = 1, 1
	return between, climb
}()

// at is the sound at a place between frames, for one who goes through it so many times as fast
// as it was written: what would come out above half the rate is left out.
func (l *Track) at(place float64, fast float32) float32 {
	if fast > 1.02 {
		return l.squeezed(place, min(fast, widest))
	}
	place = max(min(place, float64(l.written-1-reach)), float64(l.written-len(l.samples)+reach))
	whole := int(math.Floor(place))
	part := (1 - float32(place-float64(whole))) * fine
	row := int(part)
	part -= float32(row)
	mask, sum := len(l.samples)-1, float32(0)
	for i := range 2 * reach {
		from := between[row+i*fine : row+i*fine+2]
		sum += (from[0] + part*(from[1]-from[0])) * l.samples[(whole+1-reach+i)&mask]
	}
	return sum
}

func (l *Track) squeezed(place float64, fast float32) float32 {
	side := reach * fast
	place = max(min(place, float64(l.written-1)-float64(side)), float64(l.written-len(l.samples))+float64(side))
	first := int(math.Ceil(place - float64(side)))
	step, mask := fine/fast, len(l.samples)-1
	at, sum := float32(float64(first)-place)*step+reach*fine, float32(0)
	for ; at < 2*reach*fine; at += step {
		index := int(max(at, 0))
		from := between[index : index+2]
		sum += (from[0] + (at-float32(index))*(from[1]-from[0])) * l.samples[first&mask]
		first++
	}
	return sum / fast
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
		h.walked += float64(speed)
		if !h.Holds {
			out[i] = l.at(h.place(l, float64(h.Distance), speed))
			continue
		}
		way := -1
		if speed < 1 {
			way = 1
		}
		h.holding = max(0, min(h.holding+way, settled))
		sound := float32(0)
		if h.holding < settled {
			sound = h.smooth(l, speed)
		}
		if h.holding > 0 {
			part := max(0, float32(h.holding-settled/2)*(2.0/settled))
			sound += part * (h.stairs(l, speed) - sound)
		}
		out[i] = sound
	}
}

// place finds the frame that is so far away, and how many times as fast as then the line moves now.
func (h *Head) place(l *Track, distance float64, speed float32) (place float64, fast float32) {
	mask := len(l.speeds) - 1
	first := l.start - len(l.samples) + 2*reach*widest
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
func (h *Head) smooth(l *Track, speed float32) float32 {
	kept := 1 - h.Left
	place, fast := h.place(l, float64(h.Distance+0.5+h.Left/kept-speed), speed)
	next := h.round(l.at(place, fast))
	loss := (1.0/24 + 0.5*h.Left/(kept*kept)) / max(1, speed*speed)
	sound := h.past[0] + loss*(next-2*h.past[0]+h.past[1])
	h.past = [2]float32{next, h.past[0]}
	return sound
}

func (h *Head) stairs(l *Track, speed float32) float32 {
	for h.phase += speed; h.phase >= 1; {
		h.phase--
		place, _ := h.place(l, float64(h.Distance-reach*speed+h.phase), speed)
		value := h.round(l.at(place, 1))
		value += h.Left * (h.value - value)
		step := value - h.value
		h.value = value
		since := h.phase / speed * fine
		row := int(since)
		since -= float32(row)
		for i := range h.missing {
			from := climb[row+i*fine : row+i*fine+2]
			h.missing[(h.at+i)%len(h.missing)] += step * (from[0] + since*(from[1]-from[0]) - 1)
		}
	}
	sound := h.value + h.missing[h.at]
	h.missing[h.at] = 0
	h.at = (h.at + 1) % len(h.missing)
	return sound
}

func (h *Head) round(value float32) float32 {
	if h.Grain == 0 {
		return value
	}
	return h.Grain * float32(math.RoundToEven(float64(value/h.Grain)))
}
