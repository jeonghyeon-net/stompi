package effect

import (
	"reflect"
	"runtime/debug"
	"sync/atomic"
	"time"
	"unsafe"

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
func (c *Chain) plan(block time.Duration) (plan plan) {
	var all time.Duration
	for slot, blocks := range c.blocks {
		all += slot.cost * time.Duration(blocks)
	}
	plan.stages = min(1+int(float64(all)/float64(block)/full), most, max(len(c.Slots), 1))
	var sum time.Duration
	stage, index := 1, 0
	for slot, blocks := range c.blocks {
		cost := slot.cost * time.Duration(blocks)
		for stage < plan.stages && sum+cost/2 >= all*time.Duration(stage)/time.Duration(plan.stages) {
			plan.from[stage] = index
			stage++
		}
		sum += cost
		index++
	}
	for ; stage <= most; stage++ {
		plan.from[stage] = len(c.Slots)
	}
	return plan
}

// slowest is how long the stage with the most work takes.
func (c *Chain) slowest(plan plan) (longest time.Duration) {
	var sums [most]time.Duration
	stage, index := 0, 0
	for slot, blocks := range c.blocks {
		for index >= plan.from[stage+1] {
			stage++
		}
		sums[stage] += slot.cost * time.Duration(blocks)
		longest = max(longest, sums[stage])
		index++
	}
	return longest
}

// What the pedal has. The cores wait for the memory once the blocks go through more than
// the caches hold, and each model costs some more, whatever its size. Measured on the
// pedal, the slowest stage takes at most three quarters of a block's time with 13 models
// of 286 KB, 12 of 303 KB, 28 of 104 KB or 42 of 56 KB, and more than all of it with 14,
// 14, 32 or 48. What streams by is never in the caches, so it counts more than its size:
// 12 reverbs of 10 s play, and 16 are too much.
const (
	caches    = 4650 << 10
	apiece    = 60 << 10
	streaming = 3.1
	allowed   = 3 * Frames * time.Second / Rate / 4
)

// Full is how much of the pedal the chain takes with all its blocks on: more
// than 1 is too much.
func (c *Chain) Full() float32 {
	var all, longest time.Duration
	memory, streamed, shared := 0, 0, map[*float32]bool{}
	for slot, blocks := range c.blocks {
		quick := slot.quick * time.Duration(blocks)
		all += quick
		longest = max(longest, quick)
		if large, ok := slot.Block.(large); ok {
			extra := apiece
			for _, part := range large.memory(slot.Get) {
				if len(part) > 0 && !shared[&part[0]] {
					shared[&part[0]] = true
					memory += (4*len(part) + extra) * blocks
					extra = 0
				}
			}
		}
		if holder, ok := slot.Block.(holder); ok {
			_, some := holder.holds(slot.Get)
			streamed += some * blocks
		}
	}
	touched := float32(memory) + streaming*float32(streamed)
	return max(float32(max(all/most, longest))/float32(allowed), touched/caches, Held(c))
}

// holder is a block of which the memory is more than it has at first: how many bytes
// of what, some of which it may share with others, and how many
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
		for slot, blocks := range chain.blocks {
			memory := map[any]int{slot: slot.size}
			if holder, ok := slot.Block.(holder); ok {
				if held, _ := holder.holds(slot.Get); held != nil {
					memory = held
				}
			}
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

// weigh counts the bytes of what a block has, and of all that it points to.
func weigh(value reflect.Value, seen map[unsafe.Pointer]bool) (bytes int) {
	switch value.Kind() {
	case reflect.Interface:
		return weigh(value.Elem(), seen)
	case reflect.Pointer, reflect.Slice:
		if value.IsNil() || seen[value.UnsafePointer()] {
			return 0
		}
		seen[value.UnsafePointer()] = true
		if value.Kind() == reflect.Pointer {
			return int(value.Type().Elem().Size()) + weigh(value.Elem(), seen)
		}
		bytes = value.Cap() * int(value.Type().Elem().Size())
		fallthrough
	case reflect.Array:
		if value.Type().Elem().Kind() < reflect.Array { // numbers
			return bytes
		}
		for i := range value.Len() {
			bytes += weigh(value.Index(i), seen)
		}
	case reflect.Struct:
		for _, field := range value.Fields() {
			bytes += weigh(field, seen)
		}
	}
	return bytes
}

// large is a block that goes through so much memory all the time that the caches
// matter. It depends on its knobs.
type large interface {
	memory(knob func(int) float32) [][]float32
}

// remember notes the memory of the slots, for rehearse.
func (c *Chain) remember() {
	c.memory = nil
	for slot, blocks := range c.blocks {
		var all [][]float32
		for _, block := range []Block{slot.Block, slot.Twin}[:blocks] {
			if large, ok := block.(large); ok {
				all = append(all, large.memory(slot.Get)...)
			}
		}
		c.memory = append(c.memory, all)
	}
}

// heavy reports whether a slot that never played would take long to do so, as
// all its memory is far away.
func (c *Chain) heavy() bool {
	for i, slot := range c.Slots {
		if slot.home == 0 && !slot.rests() && len(c.memory[i]) > 0 {
			return true
		}
	}
	return false
}

// crew is the cores that work on a chain.
type crew struct {
	plan
	chain   *Chain
	blocks  int
	context *Context
	frames  int // frames of a block
	sound   [most]cargo
	posts   [most]post

	cold     bool // the cores fetch the chain into their caches, and it is silent
	patience int  // blocks for the helpers to come and do that

	fetches atomic.Uint64 // blocks that were cold

	alone atomic.Uint64 // stages that the audio loop did for a helper
	held  atomic.Int64  // the longest that it waited for one
}

// cargo is a block on its way through the stages.
type cargo struct {
	left, right [MaxFrames]float32
	_           [64]byte // so that no two cores write to the same line of the cache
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

// loops reports whether the looper of the pedal is in the chain that plays.
func (c *crew) loops() bool { return c.chain != nil && c.chain.loops }

// take makes a chain the one that plays. Unless everything that sounds goes on
// as before, the sound must have been faded out.
func (c *crew) take(chain *Chain, plan plan) {
	if c.stages > 1 || plan.stages > 1 {
		c.sound = [most]cargo{}
	}
	c.chain, c.plan, c.patience = chain, plan, fade/Frames
	for s := 1; s < most; s++ {
		post := &c.posts[s]
		if post.manned.Store(s < c.stages); s >= c.stages {
			continue
		}
		if post.wake == nil {
			post.wake = make(chan struct{}, 1)
			go c.help(s)
		}
		select {
		case post.wake <- struct{}{}:
		default:
		}
	}
}

// process sends a block of frames through the chain, and reports whether right
// has any sound.
func (c *crew) process(left, right []float32, context *Context) (stereo bool) {
	c.frames, c.context = len(left), context
	if c.cold {
		c.fetches.Add(1)
		c.work()
		c.cold = false
		for s := range c.stages {
			c.cold = c.cold || c.next(s) >= 0
		}
		clear(left)
		return false
	}
	c.blocks++
	copy(c.at(0).left[:], left)
	c.work()
	out := c.at(c.stages - 1)
	copy(left, out.left[:])
	copy(right, out.right[:])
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

func (c *crew) help(stage int) {
	reserveCore()
	for post := &c.posts[stage]; ; {
		switch {
		case c.try(stage):
		case post.manned.Load():
			nap()
		default:
			releaseCore()
			<-post.wake
			reserveCore()
		}
	}
}

// try does a stage if nobody has taken it.
func (c *crew) try(stage int) bool {
	post := &c.posts[stage]
	if !post.state.CompareAndSwap(given, taken) {
		return false
	}
	c.stage(stage)
	post.state.Store(idle)
	wakeCores()
	return true
}

func (c *crew) stage(stage int) {
	signal.FlushDenormals()
	if c.cold {
		c.rehearse(stage)
		return
	}
	cargo := c.at(stage)
	c.chain.process(c.from[stage], c.from[stage+1], cargo.left[:c.frames], cargo.right[:c.frames], c.context, c.blocks%timed == 0)
	for _, slot := range c.chain.Slots[c.from[stage]:c.from[stage+1]] {
		if !slot.rests() {
			slot.home = stage + 1
		}
	}
}

// next returns a slot of a stage that its core does not have in its cache, or -1.
func (c *crew) next(stage int) int {
	for i := c.from[stage]; i < c.from[stage+1]; i++ {
		if slot := c.chain.Slots[i]; slot.home != stage+1 && !slot.rests() {
			return i
		}
	}
	return -1
}

// rehearse fetches the slots of a stage into the caches of its core, as many as
// there is time for in a part of a block.
func (c *crew) rehearse(stage int) {
	start, part := time.Now(), time.Duration(c.frames)*time.Second/Rate*2/5
	for i := c.next(stage); i >= 0 && time.Since(start) < part; i = c.next(stage) {
		slot := c.chain.Slots[i]
		if slot.fetch(c.chain.memory[i]) {
			continue
		}
		if slot.home == 0 {
			slot.hush(c.frames, c.chain.stereo(i), c.context)
		}
		slot.home, slot.touched = stage+1, 0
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
func (s *Slot) hush(frames int, stereo bool, context *Context) {
	if _, ok := s.Block.(*Looper); ok {
		return // it would hear that, and it fetches little
	}
	var left, right [MaxFrames]float32
	for i := range s.values {
		s.values[i] = s.Get(i)
	}
	s.play(left[:frames], right[:frames], stereo, context)
}
