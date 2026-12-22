package effect

import (
	"math"
	"reflect"
	"runtime"
	"slices"
	"sync/atomic"
	"time"
	"unsafe"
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

	on         atomic.Bool
	parameters []atomic.Uint32 // float32 bits
	values     []float32       // for Process
	dry        [2][MaxFrames]float32
	size       int     // of the block in memory, as it came
	level      float32 // of the block against its input, going towards on
	gone       atomic.Bool
	apart      int // frames until the sides are the same again for the twin

	cost  time.Duration // that a block for one side takes while it is on
	quick time.Duration // the same, before it joined a chain

	home    int     // the core that has it in its cache, from 1, or 0 before it plays
	touched int     // numbers of its memory on the way to another core
	sum     float32 // of them
}

// NewSlot makes a slot for a block, with values for its knobs.
func NewSlot(id uint32, kind *Kind, block Block, on bool, values []float32) *Slot {
	slot := &Slot{ID: id, Kind: kind, Block: block, parameters: make([]atomic.Uint32, len(kind.Parameters)),
		values: make([]float32, len(kind.Parameters))}
	for i := range kind.Parameters {
		v := kind.Parameters[i].Default
		if i < len(values) {
			v = values[i]
		}
		slot.Set(i, v)
	}
	slot.on.Store(on)
	slot.size = weigh(reflect.ValueOf(&slot.Block).Elem(), map[unsafe.Pointer]bool{})
	return slot
}

// Warm plays a moment of silence before the slot joins a chain, and learns
// from it how long the block takes.
func (s *Slot) Warm() {
	context := &Context{Tempo: 120}
	s.cost = time.Second
	for range 5 {
		runtime.Gosched()
		start := time.Now()
		s.hush(Frames, false, context)
		s.cost = min(s.cost, time.Since(start))
	}
	s.quick = s.cost
}

// Set turns a knob, within its range.
func (s *Slot) Set(index int, value float32) {
	if index < 0 || index >= len(s.parameters) || value != value {
		return
	}
	parameter := s.Kind.Parameters[index]
	s.parameters[index].Store(math.Float32bits(min(max(value, parameter.Min), parameter.Max)))
}

func (s *Slot) Get(index int) float32 { return math.Float32frombits(s.parameters[index].Load()) }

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
	for _, slot := range c.Slots {
		if slot.ID == id {
			return slot
		}
	}
	return nil
}

// Twins reports which slots play in stereo with a block that knows only mono,
// so that they need a Twin.
func (c *Chain) Twins() (all []*Slot) {
	for slot, blocks := range c.blocks {
		if blocks == 2 {
			all = append(all, slot)
		}
	}
	return all
}

// blocks goes through the slots, with how many blocks each needs.
func (c *Chain) blocks(yield func(*Slot, int) bool) {
	stereo := false
	for _, slot := range c.Slots {
		blocks := 1
		if _, ok := inStereo(slot.Block); stereo && !ok {
			blocks = 2
		}
		if !yield(slot, blocks) {
			return
		}
		stereo = stereo || makesStereo(slot.Block)
	}
}

// Process sends a block of frames through the chain. The sound is mono, in left,
// up to the first block that makes stereo; it reports whether right has any.
func (c *Chain) Process(left, right []float32, context *Context) (stereo bool) {
	c.process(0, len(c.Slots), left, right, context, false)
	return c.stereo(len(c.Slots))
}

// process sends frames through the slots from one up to another.
func (c *Chain) process(from, to int, left, right []float32, context *Context, timed bool) {
	stereo := c.stereo(from)
	for _, slot := range c.Slots[from:to] {
		start := time.Time{}
		if timed {
			start = time.Now()
		}
		if !stereo && makesStereo(slot.Block) {
			copy(right, left)
			stereo = true
		}
		slot.process(left, right, stereo, context)
		if timed && !slot.gone.Load() {
			took := time.Since(start)
			if slot.apart > 0 {
				took /= 2
			}
			slot.cost += (took - slot.cost) / 4
		}
	}
}

// stereo reports whether the sound is stereo before a slot.
func (c *Chain) stereo(slot int) bool {
	return slices.ContainsFunc(c.Slots[:slot], func(before *Slot) bool { return makesStereo(before.Block) })
}

func (s *Slot) process(left, right []float32, stereo bool, context *Context) {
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
		s.play(left, right, stereo, context)
		return
	}
	dryL, dryR := s.dry[0][:len(left)], s.dry[1][:len(left)]
	copy(dryL, left)
	copy(dryR, right)
	s.play(left, right, stereo, context)
	for i := range left {
		s.level = towards(s.level, target, 1.0/fade)
		g := curve(s.level)
		left[i] = dryL[i] + g*(left[i]-dryL[i])
		right[i] = dryR[i] + g*(right[i]-dryR[i])
	}
}

func (s *Slot) play(left, right []float32, stereo bool, context *Context) {
	if block, ok := inStereo(s.Block); stereo && ok {
		block.ProcessStereo(left, right, s.values, context)
		return
	}
	if !stereo || s.Twin == nil {
		s.apart = 0
		s.Block.Process(left, s.values, context)
		return
	}
	// A twin rests while both sides are the same, and have been for a second.
	twin, ok := s.Twin.(sleeper)
	ok = ok && twin.sleeps()
	if !ok || !slices.Equal(left, right) {
		if ok && s.apart <= 0 {
			twin.wake(s.Block)
		}
		s.apart = Rate
	}
	s.apart -= len(left)
	s.Block.Process(left, s.values, context)
	if s.apart > 0 {
		s.Twin.Process(right, s.values, context)
	} else {
		copy(right, left)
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
	for _, slot := range c.Slots {
		if !slot.on.Load() && !slot.gone.Load() {
			return false
		}
	}
	return true
}

// curve bends a fade from 0 to 1 into an S, which starts and ends gently.
func curve(part float32) float32 { return part * part * (3 - 2*part) }
