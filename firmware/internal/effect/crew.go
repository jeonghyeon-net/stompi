package effect

import (
	"sync/atomic"
	"time"
)

// A chain that is too much for one core goes to up to most of them. Each has
// a stage, some slots in a row, and all work at the same time: the first on
// the block that just came in, the next on what the first made of the block
// before. So every core more adds the time of one block to the delay.
const (
	most = 3    // the fourth core is for everything that is not sound
	full = 0.55 // the share of a block's time that a core is planned for
)

// plan is how the slots of a chain go to the cores.
type plan struct {
	stages int
	from   [most + 1]int // the first slot of each stage
}

// plan shares out the slots, each core about the same work.
func (c *Chain) plan(block time.Duration) (p plan) {
	var all time.Duration
	for _, s := range c.Slots {
		all += s.cost
	}
	p.stages = min(1+int(float64(all)/float64(block)/full), most, max(len(c.Slots), 1))
	var sum time.Duration
	stage := 1
	for i, s := range c.Slots {
		for stage < p.stages && sum+s.cost/2 >= all*time.Duration(stage)/time.Duration(p.stages) {
			p.from[stage] = i
			stage++
		}
		sum += s.cost
	}
	for ; stage <= most; stage++ {
		p.from[stage] = len(c.Slots)
	}
	return p
}

// slowest is how long the stage with the most work takes.
func (c *Chain) slowest(p plan) (most time.Duration) {
	for s := range p.stages {
		var sum time.Duration
		for _, slot := range c.Slots[p.from[s]:p.from[s+1]] {
			sum += slot.cost
		}
		most = max(most, sum)
	}
	return most
}

// crew is the cores that work on a chain.
type crew struct {
	plan
	chain  *Chain
	blocks int
	ctx    *Context
	sound  [most][2][MaxFrames]float32 // the block in each stage
	n      int                         // its frames

	wake  [most]chan struct{}
	ready [most]atomic.Bool // a stage that nobody has begun
	done  [most]atomic.Bool
}

// take makes a chain the one that plays. Unless everything that sounds goes on
// as before, the sound must have been faded out.
func (c *crew) take(chain *Chain, p plan) {
	if c.stages > 1 || p.stages > 1 {
		c.sound = [most][2][MaxFrames]float32{}
	}
	c.chain, c.plan = chain, p
}

// process sends a block of frames through the chain, and reports whether r
// has any sound.
func (c *crew) process(l, r []float32, ctx *Context) (stereo bool) {
	c.n, c.ctx = len(l), ctx
	c.blocks++
	last := c.stages - 1
	for s := last; s > 0; s-- {
		c.sound[s] = c.sound[s-1]
		c.done[s].Store(false)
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
	copy(c.sound[0][0][:], l)
	c.stage(0)
	for s := 1; s <= last; s++ {
		if c.ready[s].CompareAndSwap(true, false) {
			c.stage(s) // its core has something else to do
		}
	}
	for s := 1; s <= last; s++ {
		for !c.done[s].Load() {
		}
	}
	copy(l, c.sound[last][0][:])
	copy(r, c.sound[last][1][:])
	return c.chain.stereo(len(c.chain.Slots))
}

func (c *crew) help(s int) {
	for range c.wake[s] {
		if c.ready[s].CompareAndSwap(true, false) {
			c.stage(s)
		}
	}
}

func (c *crew) stage(s int) {
	sound := &c.sound[s]
	c.chain.process(c.from[s], c.from[s+1], sound[0][:c.n], sound[1][:c.n], c.ctx, c.blocks%64 == 0)
	c.done[s].Store(true)
}
