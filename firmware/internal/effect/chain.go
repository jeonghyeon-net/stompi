package effect

import (
	"math"
	"reflect"
	"runtime"
	"slices"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// fade is how long a block takes to come in or go out, in frames: 10 ms,
// along an S curve.
const fade = Rate / 100

// MaxFrames is the most frames that Process takes at a time.
const MaxFrames = 256

// listening is how long a block that joins a chain hears the sound before it comes in, in
// frames: more than its lines are long, or the first of the sound would leave them as a click.
const listening = Rate / 10

// Slot is a block in a chain, with its knobs and its switch. The app turns
// them while the sound plays: Set and Switch may be called from any goroutine.
// A block that is off goes on listening, so that it comes on as if it had been on all
// the time. A chain is planned with all its blocks on, so that is no more than it may take.
type Slot struct {
	ID    uint32
	Kind  *Kind
	Block Block
	// Twin plays the right channel after a block that makes stereo.
	Twin Block

	on         atomic.Bool
	parameters []atomic.Uint32 // float32 bits
	times      []atomic.Uint32 // frames that a knob takes to get there
	values     []float32       // for Process
	walks      []walk
	playing    bool // the values are those that sound
	dry        [2][MaxFrames]float32
	size       int     // of the block in memory, as it came
	level      float32 // of the block against its input, going towards on
	gone       atomic.Bool
	tail       remains
	cut        atomic.Bool
	last       atomic.Bool // of a chain that goes: what comes in goes with it
	listens    bool        // while it is off
	context    Context
	early      int  // frames until a block that is new has heard enough
	apart      int  // frames until the sides are the same again for the twin
	away       bool // while the chain changes, though it is on
	place      int  // among the slots that stay

	cost  time.Duration // that a block for one side takes while it is on
	quick time.Duration // the same, before it joined a chain

	home    int     // the core that has it in its cache, from 1, or 0 before it plays
	touched int     // numbers of its memory on the way to another core
	sum     float32 // of them
}

// NewSlot makes a slot for a block, with values for its knobs.
func NewSlot(id uint32, kind *Kind, block Block, on bool, values []float32) *Slot {
	slot := &Slot{ID: id, Kind: kind, Block: block, parameters: make([]atomic.Uint32, len(kind.Parameters)),
		times: make([]atomic.Uint32, len(kind.Parameters)), values: make([]float32, len(kind.Parameters)),
		walks: make([]walk, len(kind.Parameters))}
	for i := range kind.Parameters {
		v := kind.Parameters[i].Default
		if i < len(values) {
			v = values[i]
		}
		slot.Set(i, v)
	}
	slot.on.Store(on)
	slot.gone.Store(!on)
	slot.listens = !kind.ringsOn() && !slices.ContainsFunc(kind.Parameters, func(parameter Parameter) bool { return parameter.Live })
	if looper, ok := block.(*Looper); !ok || !looper.Shared { // which plays already, and is no part of a chain
		slot.size = weigh(reflect.ValueOf(&slot.Block).Elem(), map[unsafe.Pointer]bool{})
	}
	return slot
}

// Warm plays a moment of silence before the slot joins a chain, and learns
// from it how long the block takes.
func (s *Slot) Warm() {
	context := &Context{Tempo: 120}
	if _, ok := s.Block.(*Looper); ok {
		s.cost = looperCost()
		s.quick = s.cost
		return
	}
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
func (s *Slot) Set(index int, value float32) { s.Move(index, value, 0) }

// Move turns a knob slowly, as a foot on a pedal that sends few steps, or a
// change of many knobs at once. A list has no way between its choices.
func (s *Slot) Move(index int, value float32, takes time.Duration) {
	if index < 0 || index >= len(s.parameters) || value != value {
		return
	}
	parameter := s.Kind.Parameters[index]
	if parameter.Choices != nil {
		takes = 0
	}
	s.times[index].Store(uint32(takes * Rate / time.Second))
	s.parameters[index].Store(math.Float32bits(parameter.Fit(value)))
}

func (s *Slot) Get(index int) float32 { return math.Float32frombits(s.parameters[index].Load()) }

// Switch turns the block on or off. It fades in and out.
func (s *Slot) Switch(on bool) { s.on.Store(on) }

func (s *Slot) On() bool { return s.on.Load() }

// Cut fades the block out with all that rings on in it, before it leaves the chain.
func (s *Slot) Cut() {
	s.cut.Store(true)
	s.on.Store(false)
}

// Gone reports whether nothing of the block sounds any more.
func (s *Slot) Gone() bool { return s.gone.Load() }

// rests reports whether the block has nothing to do. Delays and reverbs begin with
// silence, and a looper keeps what it has until a foot is on it again.
func (s *Slot) rests() bool { return !s.on.Load() && s.gone.Load() && !s.listens }

// join has the blocks that are new to a chain hear the sound before they come in.
func (c *Chain) join() {
	for _, slot := range c.Slots {
		if slot.home == 0 && slot.listens {
			slot.early = listening
		}
	}
}

// Chain is the blocks that the sound goes through, in order. A chain is not
// changed once it plays: a changed one takes its place, with the same slots
// where they stay.
type Chain struct {
	Slots []*Slot
	// Follows has the echoes of the chain before ring on beside this one.
	Follows bool

	loops  bool          // the looper of the pedal is in one of them
	wide   bool          // the sound comes in with two sides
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

// part fades out the blocks that another chain has elsewhere, or not at all, while nobody
// hears it: the blocks that stay would hear a jump, and a delay would repeat it. It reports
// whether that is done.
func (c *Chain) part(next *Chain) bool {
	if c == nil {
		return true
	}
	for _, slot := range c.Slots {
		slot.place = -1
	}
	stay := 0
	for _, slot := range next.Slots {
		if slices.Contains(c.Slots, slot) {
			slot.place = stay
			stay++
		}
	}
	done, place := true, 0
	for _, slot := range c.Slots {
		slot.away = stay > 0 && slot.place != place
		if slot.place >= 0 {
			place++
		}
		done = done && (!slot.away || slot.level == 0 && !slot.tail.rings)
	}
	return done
}

// widens reports whether a block that both chains have plays two sides in one of them and one in
// the other, where its right side would jump.
func (c *Chain) widens(next *Chain) bool {
	if c == nil {
		return false
	}
	for i, slot := range c.Slots {
		if at := slices.Index(next.Slots, slot); at >= 0 && c.stereo(i) != next.stereo(at) {
			return true
		}
	}
	return false
}

// come brings the blocks back that were away.
func (c *Chain) come() {
	for _, slot := range c.Slots {
		slot.away = false
	}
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
		if timed && !slot.rests() {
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
	return c.wide || slices.ContainsFunc(c.Slots[:slot], func(before *Slot) bool { return makesStereo(before.Block) })
}

func (s *Slot) process(left, right []float32, stereo bool, context *Context) {
	target := float32(0)
	if s.on.Load() && !s.away {
		target = 1
	}
	if s.level == 0 && !s.tail.rings {
		s.playing = false
		if s.early > 0 || target == 0 {
			s.gone.Store(target == 0)
			s.listen(left, right, stereo, context)
			return
		}
	}
	s.gone.Store(false)
	if target == 1 || !s.Kind.ringsOn() { // echoes that ring on stay as they were
		s.turn(len(left))
	}
	if s.level == 1 && target == 1 && s.tail.level == 1 {
		s.play(left, right, stereo, context)
		return
	}
	dryL, dryR := s.dry[0][:len(left)], s.dry[1][:len(left)]
	copy(dryL, left)
	copy(dryR, right)
	if s.Kind.ringsOn() {
		s.ring(left, right, target, stereo, context)
		return
	}
	s.play(left, right, stereo, context)
	for i := range left {
		s.level = towards(s.level, target, 1.0/fade)
		g := curve(s.level)
		left[i] = dryL[i] + g*(left[i]-dryL[i])
		right[i] = dryR[i] + g*(right[i]-dryR[i])
	}
	s.tail.level = 1
}

// listen has the block hear the sound, which stays as it is.
func (s *Slot) listen(left, right []float32, stereo bool, context *Context) {
	if !s.listens {
		return
	}
	if s.early > 0 {
		s.context = *context
		s.context.New = true
		context = &s.context
	}
	s.early = max(s.early-len(left), 0)
	s.turn(len(left))
	left, right = s.dry[0][:copy(s.dry[0][:], left)], s.dry[1][:copy(s.dry[1][:], right)]
	s.play(left, right, stereo, context)
}

// turn brings the values to where the knobs are, or on their way there.
func (s *Slot) turn(frames int) {
	for i := range s.values {
		to, takes := s.Get(i), s.times[i].Load()
		switch {
		case s.values[i] == to:
		case takes == 0 || !s.playing:
			s.values[i], s.walks[i].to = to, to
		case s.Kind.Parameters[i].Log:
			s.values[i] = signal.Exp2(s.walks[i].next(signal.Log2(s.values[i]), signal.Log2(to), takes, frames))
			if s.walks[i].there {
				s.values[i] = to
			}
		default:
			s.values[i] = s.walks[i].next(s.values[i], to, takes, frames)
		}
	}
	s.playing = true
}

// walk is the way of a number to another one, at the same speed all along.
type walk struct {
	to, step float32
	there    bool
}

// next goes on for some frames. The whole way takes as many as takes says.
func (w *walk) next(at, to float32, takes uint32, frames int) float32 {
	if to != w.to {
		w.to, w.step = to, max(to-at, at-to)/float32(max(takes, 1))
	}
	at = towards(at, to, w.step*float32(frames))
	w.there = at == to
	return at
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

// curve bends a fade from 0 to 1 into an S, which starts and ends gently.
func curve(part float32) float32 { return part * part * (3 - 2*part) }
