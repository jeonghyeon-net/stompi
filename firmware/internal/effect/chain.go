package effect

import (
	"math"
	"runtime"
	"slices"
	"sync/atomic"
	"time"
)

// fade is how long a block takes to come in or go out, in frames: 10 ms,
// along an S curve.
const fade = Rate / 100

// MaxFrames is the most frames that Process takes at a time.
const MaxFrames = 256

// Slot is a block in a chain, with its knobs and its switch. The app turns
// them while the sound plays: Set and Switch may be called from any goroutine.
type Slot struct {
	ID    uint32
	Kind  *Kind
	Block Block
	// Twin plays the right channel after a block that makes stereo.
	Twin Block

	on     atomic.Bool
	params []atomic.Uint32 // float32 bits
	values []float32       // for Process
	dry    [2][MaxFrames]float32
	level  float32 // of the block against its input, going towards on
	gone   atomic.Bool
	apart  int // frames until the sides are the same again for the twin

	cost  time.Duration // that a block for one side takes while it is on
	quick time.Duration // the same, before it joined a chain

	home    int     // the core that has it in its cache, from 1, or 0 before it plays
	touched int     // numbers of its memory on the way to another core
	sum     float32 // of them
}

// NewSlot makes a slot for a block, with values for its knobs.
func NewSlot(id uint32, k *Kind, b Block, on bool, values []float32) *Slot {
	s := &Slot{ID: id, Kind: k, Block: b, params: make([]atomic.Uint32, len(k.Params)),
		values: make([]float32, len(k.Params))}
	for i := range k.Params {
		v := k.Params[i].Default
		if i < len(values) {
			v = values[i]
		}
		s.Set(i, v)
	}
	s.on.Store(on)
	return s
}

// Warm plays a moment of silence before the slot joins a chain, and learns
// from it how long the block takes.
func (s *Slot) Warm() {
	ctx := &Context{Tempo: 120}
	s.cost = time.Second
	for range 5 {
		runtime.Gosched()
		start := time.Now()
		s.hush(Frames, false, ctx)
		s.cost = min(s.cost, time.Since(start))
	}
	s.quick = s.cost
}

// Set turns a knob, within its range.
func (s *Slot) Set(i int, v float32) {
	if i < 0 || i >= len(s.params) || v != v {
		return
	}
	p := s.Kind.Params[i]
	s.params[i].Store(math.Float32bits(min(max(v, p.Min), p.Max)))
}

func (s *Slot) Get(i int) float32 { return math.Float32frombits(s.params[i].Load()) }

// Switch turns the block on or off. It fades in and out.
func (s *Slot) Switch(on bool) { s.on.Store(on) }

func (s *Slot) On() bool { return s.on.Load() }

// Chain is the blocks that the sound goes through, in order. A chain is not
// changed once it plays: a changed one takes its place, with the same slots
// where they stay.
type Chain struct {
	Slots  []*Slot
	memory [][][]float32 // that the blocks of each slot go through all the time
}

// Slot returns the slot with an ID, or nil.
func (c *Chain) Slot(id uint32) *Slot {
	for _, s := range c.Slots {
		if s.ID == id {
			return s
		}
	}
	return nil
}

// Twins reports which slots play in stereo with a block that knows only mono,
// so that they need a Twin.
func (c *Chain) Twins() (all []*Slot) {
	for s, blocks := range c.blocks {
		if blocks == 2 {
			all = append(all, s)
		}
	}
	return all
}

// blocks goes through the slots, with how many blocks each needs.
func (c *Chain) blocks(yield func(*Slot, int) bool) {
	stereo := false
	for _, s := range c.Slots {
		blocks := 1
		if _, ok := inStereo(s.Block); stereo && !ok {
			blocks = 2
		}
		if !yield(s, blocks) {
			return
		}
		stereo = stereo || makesStereo(s.Block)
	}
}

// Process sends a block of frames through the chain. The sound is mono, in l,
// up to the first block that makes stereo; it reports whether r has any.
func (c *Chain) Process(l, r []float32, ctx *Context) (stereo bool) {
	c.process(0, len(c.Slots), l, r, ctx, false)
	return c.stereo(len(c.Slots))
}

// process sends frames through the slots from one up to another.
func (c *Chain) process(from, to int, l, r []float32, ctx *Context, timed bool) {
	stereo := c.stereo(from)
	for _, s := range c.Slots[from:to] {
		start := time.Time{}
		if timed {
			start = time.Now()
		}
		if !stereo && makesStereo(s.Block) {
			copy(r, l)
			stereo = true
		}
		s.process(l, r, stereo, ctx)
		if timed && !s.gone.Load() {
			took := time.Since(start)
			if s.apart > 0 {
				took /= 2
			}
			s.cost += (took - s.cost) / 4
		}
	}
}

// stereo reports whether the sound is stereo before a slot.
func (c *Chain) stereo(slot int) bool {
	return slices.ContainsFunc(c.Slots[:slot], func(s *Slot) bool { return makesStereo(s.Block) })
}

func (s *Slot) process(l, r []float32, stereo bool, ctx *Context) {
	target := float32(0)
	if s.on.Load() {
		target = 1
	}
	s.gone.Store(s.level == 0 && target == 0)
	if s.level == 0 && target == 0 {
		return
	}
	for i := range s.values {
		s.values[i] = s.Get(i)
	}
	if s.level == 1 && target == 1 {
		s.play(l, r, stereo, ctx)
		return
	}
	dryL, dryR := s.dry[0][:len(l)], s.dry[1][:len(l)]
	copy(dryL, l)
	copy(dryR, r)
	s.play(l, r, stereo, ctx)
	for i := range l {
		s.level = towards(s.level, target, 1.0/fade)
		g := curve(s.level)
		l[i] = dryL[i] + g*(l[i]-dryL[i])
		r[i] = dryR[i] + g*(r[i]-dryR[i])
	}
}

func (s *Slot) play(l, r []float32, stereo bool, ctx *Context) {
	if b, ok := inStereo(s.Block); stereo && ok {
		b.ProcessStereo(l, r, s.values, ctx)
		return
	}
	if !stereo || s.Twin == nil {
		s.apart = 0
		s.Block.Process(l, s.values, ctx)
		return
	}
	// A twin rests while both sides are the same, and have been for a second.
	twin, ok := s.Twin.(sleeper)
	ok = ok && twin.sleeps()
	if !ok || !slices.Equal(l, r) {
		if ok && s.apart <= 0 {
			twin.wake(s.Block)
		}
		s.apart = Rate
	}
	s.apart -= len(l)
	s.Block.Process(l, s.values, ctx)
	if s.apart > 0 {
		s.Twin.Process(r, s.values, ctx)
	} else {
		copy(r, l)
	}
}

// sleeper is a block that may sleep, and wakes to go on from where another one
// with the same file and knobs is.
type sleeper interface {
	sleeps() bool
	wake(from Block)
}

// quiet reports whether every block switched off has faded out.
func (c *Chain) quiet() bool {
	for _, s := range c.Slots {
		if !s.on.Load() && !s.gone.Load() {
			return false
		}
	}
	return true
}

// curve bends a fade from 0 to 1 into an S, which starts and ends gently.
func curve(t float32) float32 { return t * t * (3 - 2*t) }
