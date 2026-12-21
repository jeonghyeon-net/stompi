package effect

import (
	"math"
	"sync/atomic"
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

	on     atomic.Bool
	params []atomic.Uint32 // float32 bits
	values []float32       // for Process
	dry    []float32
	level  float32 // of the block against its input, going towards on
	gone   atomic.Bool
}

// NewSlot makes a slot for a block, with values for its knobs.
func NewSlot(id uint32, k *Kind, b Block, on bool, values []float32) *Slot {
	s := &Slot{ID: id, Kind: k, Block: b, params: make([]atomic.Uint32, len(k.Params)),
		values: make([]float32, len(k.Params)), dry: make([]float32, MaxFrames)}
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
	Slots []*Slot
}

// Process sends a block of frames through the chain.
func (c *Chain) Process(x []float32, ctx *Context) {
	for _, s := range c.Slots {
		s.process(x, ctx)
	}
}

func (s *Slot) process(x []float32, ctx *Context) {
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
		s.Block.Process(x, s.values, ctx)
		return
	}
	dry := s.dry[:len(x)]
	copy(dry, x)
	s.Block.Process(x, s.values, ctx)
	step := float32(1) / fade
	for i := range x {
		if s.level < target {
			s.level = min(s.level+step, 1)
		} else if s.level > target {
			s.level = max(s.level-step, 0)
		}
		x[i] = dry[i] + curve(s.level)*(x[i]-dry[i])
	}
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
