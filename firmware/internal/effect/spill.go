package effect

import "time"

// spill is the end of a chain that another took the place of: from a delay or reverb on, which
// hears nothing any more and rings on beside the new chain.
type spill struct {
	Chain
	remains
	context     Context
	left, right [MaxFrames]float32
}

// spills returns the first slot from which on a chain rings on in a time for each block, or -1. All
// that follows a delay has to come along, or its echoes would sound otherwise all at once.
func (c *Chain) spills(from int, room time.Duration) int {
	first := -1
	for i := len(c.Slots) - 1; i >= from; i-- {
		slot := c.Slots[i]
		if room -= slot.cost; slot.Twin != nil {
			room -= slot.cost
		}
		if room < 0 {
			break
		}
		if slot.Kind.ringsOn() && slot.on.Load() && slot.level == 1 {
			first = i
		}
	}
	return first
}

// leave has the end of a chain hear nothing more. What plays by itself, as a loop, goes.
func (c *Chain) leave(first int) {
	c.Slots[first].last.Store(true)
	for i, slot := range c.Slots[first:] {
		if i == 0 || !slot.Kind.ringsOn() && !slot.listens {
			slot.Switch(false)
		}
	}
}

// take keeps the end of a chain.
func (s *spill) take(chain *Chain, first int, context Context) {
	s.Slots = s.Slots[:0]
	for _, slot := range chain.Slots[first:] {
		if _, ok := slot.Block.(*Looper); !ok { // which plays on in the next chain
			s.Slots = append(s.Slots, slot)
		}
	}
	s.wide, s.context, s.remains = chain.stereo(first), context, remains{rings: true, level: 1}
}

// pour makes the next frames of what rings on, which go on until it is silent, or has to end.
func (s *spill) pour(count int, end bool) [2][]float32 {
	left, right := s.left[:count], s.right[:count]
	clear(left)
	clear(right)
	if !s.rings {
		return [2][]float32{left, right}
	}
	stereo := s.Process(left, right, &s.context)
	if !stereo {
		copy(right, left)
	}
	open, step := s.fades(end)
	var peak float32
	for i := range left {
		s.level = towards(s.level, open, step)
		peak = max(peak, left[i], -left[i], right[i], -right[i])
		left[i] *= curve(s.level)
		right[i] *= curve(s.level)
	}
	if s.lasts(peak, count); !s.rings {
		s.stop()
	}
	return [2][]float32{left, right}
}

// stop lets go of the blocks.
func (s *spill) stop() {
	s.rings = false
	clear(s.Slots)
	s.Slots = s.Slots[:0]
}
