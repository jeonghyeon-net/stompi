package effect

import (
	"slices"

	"github.com/jeonghyeon-net/stompi/firmware/internal/gentle"
	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// mostLayers is how many overdubs can be undone at most.
const mostLayers = 8

// loopTape has room for a loop and, in parts of the same length, for the loop as it was with each
// of the last overdubs. It holds anything where nothing was recorded.
type loopTape struct {
	sides   [2][]float32
	longest int
	length  int // of the loop
	parts   int
	layering
	before layering // the last overdub

	target  int // the layer that an overdub goes to
	from    int // so many frames to both sides of this one are on it already,
	copied  int
	copying bool
}

// layering is in which part each layer is, which one plays and which is the last.
type layering struct {
	order   [mostLayers + 1]int
	at, top int
}

func newLoopTape(longest, room int) loopTape {
	return loopTape{sides: [2][]float32{gentle.Blank[float32](room), gentle.Blank[float32](room)}, longest: longest}
}

// cut makes a loop of the first frames of the tape.
func (t *loopTape) cut(length int) {
	t.length, t.parts = length, min(len(t.sides[0])/length, mostLayers+1)
	t.layering, t.target, t.copying = layering{}, 0, false
}

func (t *loopTape) offset(layer int) int { return t.order[layer] * t.length }

// place is where a frame of the layer that plays is: one that is not copied yet is as in the
// layer before.
func (t *loopTape) place(cell int) int {
	layer := t.at
	if t.copying && layer == t.target && !t.has(cell) {
		layer--
	}
	return t.offset(layer) + cell
}

func (t *loopTape) has(cell int) bool {
	after := cell - t.from
	if after < 0 {
		after += t.length
	}
	return after < t.copied || t.length-after <= t.copied
}

// read returns the loop between two frames, by a cubic Hermite curve.
func (t *loopTape) read(cell int, part float32) (sound [2]float32) {
	if part == 0 {
		at := t.place(cell)
		return [2]float32{t.sides[0][at], t.sides[1][at]}
	}
	var places [4]int
	for i := range places {
		places[i] = t.place((cell + i - 1 + t.length) % t.length)
	}
	for side, all := range t.sides {
		a, b, c, d := all[places[0]], all[places[1]], all[places[2]], all[places[3]]
		c1 := 0.5 * (c - a)
		c2 := a - 2.5*b + 2*c - 0.5*d
		c3 := 0.5*(d-a) + 1.5*(b-c)
		sound[side] = ((c3*part+c2)*part+c1)*part + b
	}
	return sound
}

// layer begins an overdub at a frame. It goes over the one before while that is not all
// there yet, or when there is no room for another.
func (t *loopTape) layer(cell int) {
	if t.parts < 2 || t.copying && t.at == t.target {
		t.target = t.at
		return
	}
	free := 0
	for free < t.parts && slices.Contains(t.order[:t.top+1], free) {
		free++
	}
	switch {
	case free < t.parts:
	case t.top > t.at: // what was undone does not come back
		free = t.order[t.top]
		t.top--
	default: // the oldest one goes
		free = t.order[0]
		copy(t.order[:], t.order[1:])
		t.at--
		t.top--
	}
	t.before = t.layering
	t.target = t.at + 1
	t.at, t.top, t.order[t.target] = t.target, t.target, free
	t.from, t.copied, t.copying = max(cell, 0), 0, true
	t.copy(2 * MaxFrames)
}

// copy goes on with the copy that an overdub needs, much faster than the head goes.
func (t *loopTape) copy(pairs int) {
	if !t.copying {
		return
	}
	from, to := t.offset(t.target-1), t.offset(t.target)
	for range pairs {
		if 2*t.copied >= t.length {
			t.copying = false
			return
		}
		for _, cell := range [2]int{t.from + t.copied, t.from - 1 - t.copied} {
			cell = (cell + t.length) % t.length
			for _, side := range t.sides {
				side[to+cell] = side[from+cell]
			}
		}
		t.copied++
	}
}

// add writes to the layer of the overdub, over some of what is there.
func (t *loopTape) add(cell int, keep float32, sound [2]float32) {
	at := t.offset(t.target) + cell
	for side, all := range t.sides {
		all[at] = signal.Bound(keep*all[at] + sound[side])
	}
}

func (t *loopTape) layers() int { return t.at }

func (t *loopTape) undone() int { return t.top - t.at }

// drop takes the layer of the last overdub off as if it had never been.
func (t *loopTape) drop() {
	if t.at > 0 && t.at == t.target {
		t.layering, t.copying = t.before, false
	}
}
