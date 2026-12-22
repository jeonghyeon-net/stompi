package effect

import (
	"sync/atomic"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/dsp"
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
	n      int // frames of a block
	sound  [most]cargo
	posts  [most]post

	alone atomic.Uint64 // stages that the audio loop did for a helper
	held  atomic.Int64  // the longest that it waited for one
}

// cargo is a block on its way through the stages.
type cargo struct {
	l, r [MaxFrames]float32
	_    [64]byte // so that no two cores write to the same line of the cache
}

// post is where the audio loop gives a stage to its helper. The helper of a
// stage that is manned stays on its core between the blocks: one that slept
// would have to wait for a core while other goroutines keep them busy.
type post struct {
	state  atomic.Uint32
	manned atomic.Bool
	wake   chan struct{}
	_      [64]byte
}

// The states of a post. A stage that its helper has not taken by the time the
// audio loop is done with its own, the audio loop takes itself.
const (
	idle = iota
	given
	taken
)

// take makes a chain the one that plays. Unless everything that sounds goes on
// as before, the sound must have been faded out.
func (c *crew) take(chain *Chain, p plan) {
	if c.stages > 1 || p.stages > 1 {
		c.sound = [most]cargo{}
	}
	c.chain, c.plan = chain, p
	for s := 1; s < most; s++ {
		p := &c.posts[s]
		if p.manned.Store(s < c.stages); s >= c.stages {
			continue
		}
		if p.wake == nil {
			p.wake = make(chan struct{}, 1)
			go c.help(s)
		}
		select {
		case p.wake <- struct{}{}:
		default:
		}
	}
}

// process sends a block of frames through the chain, and reports whether r
// has any sound.
func (c *crew) process(l, r []float32, ctx *Context) (stereo bool) {
	c.n, c.ctx = len(l), ctx
	c.blocks++
	copy(c.at(0).l[:], l)
	for s := 1; s < c.stages; s++ {
		c.posts[s].state.Store(given)
	}
	c.stage(0)
	for s := 1; s < c.stages; s++ {
		if c.try(s) {
			c.alone.Add(1)
		}
	}
	if c.stages > 1 {
		start := time.Now()
		for s := 1; s < c.stages; s++ {
			for p := &c.posts[s]; p.state.Load() != idle; {
				p.wait(taken)
			}
		}
		c.held.Store(max(c.held.Load(), int64(time.Since(start))))
	}
	out := c.at(c.stages - 1)
	copy(l, out.l[:])
	copy(r, out.r[:])
	return c.chain.stereo(len(c.chain.Slots))
}

// at returns the block that a stage works on: the one that the stage before
// had last.
func (c *crew) at(stage int) *cargo { return &c.sound[(c.blocks+c.stages-stage)%c.stages] }

func (c *crew) help(s int) {
	for p := &c.posts[s]; ; {
		switch {
		case c.try(s):
		case p.manned.Load():
			p.wait(idle)
		default:
			<-p.wake
		}
	}
}

// wait waits a moment for the state to change. The runtime can only stop a
// goroutine that waits where it calls a function of Go, which this is.
//
//go:noinline
func (p *post) wait(state uint32) { dsp.Await(&p.state, state) }

// try does a stage if nobody has taken it.
func (c *crew) try(s int) bool {
	p := &c.posts[s]
	if !p.state.CompareAndSwap(given, taken) {
		return false
	}
	c.stage(s)
	p.state.Store(idle)
	return true
}

func (c *crew) stage(s int) {
	dsp.FlushDenormals()
	b := c.at(s)
	c.chain.process(c.from[s], c.from[s+1], b.l[:c.n], b.r[:c.n], c.ctx, c.blocks%64 == 0)
}
