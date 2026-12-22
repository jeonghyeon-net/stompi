package effect

import (
	"runtime/debug"
	"sync/atomic"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// A chain that is too much for one core goes to up to most of them. Each has
// a stage, some slots in a row, and all work at the same time: the first on
// the block that just came in, the next on what the first made of the block
// before. So every core more adds the time of one block to the delay.
const (
	most = 3    // the fourth core is for everything that is not sound
	full = 0.55 // the share of a block's time that a core is planned for

	timed = 64 // blocks from one whose slots are timed to the next
)

// plan is how the slots of a chain go to the cores.
type plan struct {
	stages int
	from   [most + 1]int // the first slot of each stage
}

// plan shares out the slots, each core about the same work.
func (c *Chain) plan(block time.Duration) (p plan) {
	var all time.Duration
	for s, blocks := range c.blocks {
		all += s.cost * time.Duration(blocks)
	}
	p.stages = min(1+int(float64(all)/float64(block)/full), most, max(len(c.Slots), 1))
	var sum time.Duration
	stage, i := 1, 0
	for s, blocks := range c.blocks {
		cost := s.cost * time.Duration(blocks)
		for stage < p.stages && sum+cost/2 >= all*time.Duration(stage)/time.Duration(p.stages) {
			p.from[stage] = i
			stage++
		}
		sum += cost
		i++
	}
	for ; stage <= most; stage++ {
		p.from[stage] = len(c.Slots)
	}
	return p
}

// slowest is how long the stage with the most work takes.
func (c *Chain) slowest(p plan) (longest time.Duration) {
	var sums [most]time.Duration
	stage, i := 0, 0
	for s, blocks := range c.blocks {
		for i >= p.from[stage+1] {
			stage++
		}
		sums[stage] += s.cost * time.Duration(blocks)
		longest = max(longest, sums[stage])
		i++
	}
	return longest
}

// What the pedal has. The cores wait for the memory once the blocks go through
// more than the caches hold, 3.5 MB for three cores: measured with 12 to 21
// models, the slowest stage takes 37.5 % of a block's time for each MB over 1.76.
// 13 models of 286 KB play, and 14 have blocks that take longer than they last.
// What streams by is never in the caches, so it counts more than its size: 12
// reverbs of 10 s play, and 16 are too much.
const (
	caches    = 15 << 18
	streaming = 2.5
	allowed   = 3 * Frames * time.Second / Rate / 4
)

// Full is how much of the pedal the chain takes with all its blocks on: more
// than 1 is too much.
func (c *Chain) Full() float32 {
	var all, longest time.Duration
	memory, streamed, shared := 0, 0, map[*float32]bool{}
	for s, blocks := range c.blocks {
		quick := s.quick * time.Duration(blocks)
		all += quick
		longest = max(longest, quick)
		if b, ok := s.Block.(large); ok {
			for _, part := range b.memory(s.Get) {
				if len(part) > 0 && !shared[&part[0]] {
					shared[&part[0]] = true
					memory += 4 * len(part) * blocks
				}
			}
		}
		if b, ok := s.Block.(holder); ok {
			_, some := b.holds(s.Get)
			streamed += some * blocks
		}
	}
	touched := float32(memory) + streaming*float32(streamed)
	return max(float32(max(all/most, longest))/float32(allowed), touched/caches, Held(c))
}

// holder is a block that needs so much memory that the pedal may run out of it:
// how many bytes of what, some of which it may share with others, and how many
// it goes through for each block of sound. It depends on its knobs, and not on
// what is made already.
type holder interface {
	holds(knob func(int) float32) (memory map[any]int, streamed int)
}

// Held is how much chains have of the memory that one may take: a quarter of
// what the program may use before it collects garbage without end. So two
// chains, of which one goes and one comes, leave room for all the rest.
func Held(chains ...*Chain) float32 {
	known, all := map[any]bool{}, 0
	for _, chain := range chains {
		for s, blocks := range chain.blocks {
			b, ok := s.Block.(holder)
			if !ok {
				continue
			}
			memory, _ := b.holds(s.Get)
			for what, bytes := range memory {
				if !known[what] {
					known[what] = true
					all += bytes * blocks
				}
			}
		}
	}
	return float32(all) / float32(debug.SetMemoryLimit(-1)/4)
}

// large is a block that goes through so much memory all the time that the caches
// matter. It depends on its knobs.
type large interface {
	memory(knob func(int) float32) [][]float32
}

// remember notes the memory of the slots, for rehearse.
func (c *Chain) remember() {
	c.memory = nil
	for s, blocks := range c.blocks {
		var all [][]float32
		for _, block := range []Block{s.Block, s.Twin}[:blocks] {
			if b, ok := block.(large); ok {
				all = append(all, b.memory(s.Get)...)
			}
		}
		c.memory = append(c.memory, all)
	}
}

// heavy reports whether a slot that never played would take long to do so, as
// all its memory is far away.
func (c *Chain) heavy() bool {
	for i, s := range c.Slots {
		if s.home == 0 && s.on.Load() && len(c.memory[i]) > 0 {
			return true
		}
	}
	return false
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

	cold     bool // the cores fetch the chain into their caches, and it is silent
	patience int  // blocks for the helpers to come and do that

	fetches atomic.Uint64 // blocks that were cold

	alone atomic.Uint64 // stages that the audio loop did for a helper
	held  atomic.Int64  // the longest that it waited for one
}

// cargo is a block on its way through the stages.
type cargo struct {
	l, r [MaxFrames]float32
	_    [64]byte // so that no two cores write to the same line of the cache
}

// post is where the audio loop gives a stage to its helper. The helper of a
// stage that is manned has a core of its own, which naps between the blocks.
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
	c.chain, c.plan, c.patience = chain, p, fade/Frames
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
	if c.cold {
		c.fetches.Add(1)
		c.work()
		c.cold = false
		for s := range c.stages {
			c.cold = c.cold || c.next(s) >= 0
		}
		clear(l)
		return false
	}
	c.blocks++
	copy(c.at(0).l[:], l)
	c.work()
	out := c.at(c.stages - 1)
	copy(l, out.l[:])
	copy(r, out.r[:])
	return c.chain.stereo(len(c.chain.Slots))
}

// work has all the stages done.
func (c *crew) work() {
	for s := 1; s < c.stages; s++ {
		c.posts[s].state.Store(given)
	}
	if c.stages > 1 {
		wakeCores()
	}
	c.stage(0)
	missing := false
	for s := 1; s < c.stages; s++ {
		// what the audio loop fetched for a helper would be in the wrong cache
		if c.cold && c.patience > 0 && c.posts[s].state.CompareAndSwap(given, idle) {
			missing = true
		} else if c.try(s) {
			c.alone.Add(1)
		}
	}
	if missing {
		c.patience--
	}
	if c.stages > 1 {
		start := time.Now()
		for s := 1; s < c.stages; s++ {
			for c.posts[s].state.Load() != idle {
				nap()
			}
		}
		c.held.Store(max(c.held.Load(), int64(time.Since(start))))
	}
}

// at returns the block that a stage works on: the one that the stage before
// had last.
func (c *crew) at(stage int) *cargo { return &c.sound[(c.blocks+c.stages-stage)%c.stages] }

func (c *crew) help(s int) {
	reserveCore()
	for p := &c.posts[s]; ; {
		switch {
		case c.try(s):
		case p.manned.Load():
			nap()
		default:
			releaseCore()
			<-p.wake
			reserveCore()
		}
	}
}

// try does a stage if nobody has taken it.
func (c *crew) try(s int) bool {
	p := &c.posts[s]
	if !p.state.CompareAndSwap(given, taken) {
		return false
	}
	c.stage(s)
	p.state.Store(idle)
	wakeCores()
	return true
}

func (c *crew) stage(s int) {
	signal.FlushDenormals()
	if c.cold {
		c.rehearse(s)
		return
	}
	b := c.at(s)
	c.chain.process(c.from[s], c.from[s+1], b.l[:c.n], b.r[:c.n], c.ctx, c.blocks%timed == 0)
	for _, slot := range c.chain.Slots[c.from[s]:c.from[s+1]] {
		if !slot.gone.Load() {
			slot.home = s + 1
		}
	}
}

// next returns a slot of a stage that its core does not have in its cache, or -1.
func (c *crew) next(s int) int {
	for i := c.from[s]; i < c.from[s+1]; i++ {
		if slot := c.chain.Slots[i]; slot.home != s+1 && slot.on.Load() {
			return i
		}
	}
	return -1
}

// rehearse fetches the slots of a stage into the caches of its core, as many as
// there is time for in a part of a block.
func (c *crew) rehearse(s int) {
	start, part := time.Now(), time.Duration(c.n)*time.Second/Rate*2/5
	for i := c.next(s); i >= 0 && time.Since(start) < part; i = c.next(s) {
		slot := c.chain.Slots[i]
		if slot.fetch(c.chain.memory[i]) {
			continue
		}
		if slot.home == 0 {
			slot.hush(c.n, c.chain.stereo(i), c.ctx)
		}
		slot.home, slot.touched = s+1, 0
	}
}

// fetch reads the next piece of a slot's memory, if there is more.
func (s *Slot) fetch(memory [][]float32) bool {
	const piece = 16 << 10
	at := s.touched
	for _, part := range memory {
		if at < len(part) {
			part = part[at:min(at+piece, len(part))]
			s.sum += signal.Touch(part)
			s.touched += len(part)
			return true
		}
		at -= len(part)
	}
	return false
}

// hush plays a block of silence that nobody hears.
func (s *Slot) hush(frames int, stereo bool, ctx *Context) {
	var l, r [MaxFrames]float32
	for i := range s.values {
		s.values[i] = s.Get(i)
	}
	s.play(l[:frames], r[:frames], stereo, ctx)
}
