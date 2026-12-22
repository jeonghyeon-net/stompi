package effect

import (
	"sync/atomic"
	"time"
)

// A long chain is worked on by up to most cores at once, without any delay for
// it: the block of frames is cut into slices, and while one core has a slice
// go through the first slots, the next one has the slice before it go through
// the slots after them.
const (
	most   = 3 // the fourth core is for everything that is not sound
	pieces = 4
)

// crew is the cores that work on a chain.
type crew struct {
	wake  [most]chan struct{}
	ready [most]atomic.Bool  // a stage of the block that nobody has taken yet
	done  [most]atomic.Int32 // the slices that went through a stage

	chain  *Chain
	stages int
	from   [most + 1]int // the first slot of each stage
	blocks int           // that the chain has played
	timed  bool          // whether the slots measure this one

	l, r []float32
	ctx  *Context
}

// process sends a block of frames through the chain, and reports whether r
// has any sound.
func (c *crew) process(chain *Chain, l, r []float32, ctx *Context) (stereo bool) {
	if c.chain != chain {
		c.chain, c.blocks = chain, 0
	}
	if c.blocks <= 1 || c.blocks%512 == 1 {
		c.plan(time.Duration(len(l)) * time.Second / Rate)
	}
	c.timed = c.blocks%64 == 0
	c.blocks++
	c.l, c.r, c.ctx = l, r, ctx
	for s := range c.stages {
		c.done[s].Store(0)
	}
	for s := 1; s < c.stages; s++ {
		c.ready[s].Store(true)
		if c.wake[s] == nil {
			c.wake[s] = make(chan struct{}, 1)
			go c.help(s)
		}
		select {
		case c.wake[s] <- struct{}{}:
		default:
		}
	}
	c.stage(0)
	for s := 1; s < c.stages; s++ {
		if c.ready[s].CompareAndSwap(true, false) {
			c.stage(s) // its core has something else to do
		}
	}
	for c.stages > 1 && c.done[c.stages-1].Load() < pieces {
	}
	if c.timed {
		for _, s := range chain.Slots {
			if s.cost == 0 || c.blocks == 1 {
				s.cost = s.spent
			}
			s.cost += (s.spent - s.cost) / 4
			s.spent = 0
		}
	}
	return chain.stereo(len(chain.Slots))
}

// plan shares the slots out to as few cores as the time they take needs, each
// with about the same work. A slot that is new counts as a heavy one.
func (c *crew) plan(block time.Duration) {
	var all time.Duration
	for _, s := range c.chain.Slots {
		if s.cost == 0 {
			s.cost = block / 16
		}
		all += s.cost
	}
	c.stages = 1 + min(int(all*4/block), most-1)
	var sum time.Duration
	stage := 1
	for i, s := range c.chain.Slots {
		for stage < c.stages && sum+s.cost/2 >= all*time.Duration(stage)/time.Duration(c.stages) {
			c.from[stage] = i
			stage++
		}
		sum += s.cost
	}
	for ; stage <= most; stage++ {
		c.from[stage] = len(c.chain.Slots)
	}
}

func (c *crew) help(s int) {
	for range c.wake[s] {
		if c.ready[s].CompareAndSwap(true, false) {
			c.stage(s)
		}
	}
}

// stage has every slice go through the slots of a stage.
func (c *crew) stage(s int) {
	n := pieces
	if c.stages == 1 {
		n = 1
	}
	size := len(c.l) / n
	for i := range n {
		for s > 0 && int(c.done[s-1].Load()) <= i {
		}
		to := (i + 1) * size
		if i == n-1 {
			to = len(c.l)
		}
		c.chain.process(c.from[s], c.from[s+1], c.l[i*size:to], c.r[i*size:to], c.ctx, c.timed)
		c.done[s].Add(1)
	}
}
