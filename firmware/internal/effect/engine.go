package effect

import (
	"math"
	"sync/atomic"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/dsp"
)

// Engine is what the audio loop runs for each block: the chain, the bypass,
// the mute and a limiter that keeps the output from clipping hard. Its
// methods other than Run may be called from any goroutine.
type Engine struct {
	next   atomic.Pointer[change]
	bypass atomic.Bool
	mute   atomic.Bool
	tempo  atomic.Uint32 // float32 bits
	faults atomic.Uint64
	load   atomic.Uint64 // the mean and the most, in ten-thousandths of the time a block lasts
	read   atomic.Bool   // the most was read, so it starts again
	input  atomic.Uint32 // the loudest input since then, as float32 bits

	playing     *Chain
	level       float32 // of the chain, which dips while it is changed
	wet, volume float32 // follow the bypass and the mute
	x, dry      [MaxFrames]float32
	ctx         Context
	mean, most  float32
	loudest     float32
}

type change struct {
	chain *Chain
	dip   bool
}

func NewEngine() *Engine {
	e := &Engine{level: 1, wet: 1, volume: 1}
	e.SetTempo(120)
	return e
}

// Use plays a chain from the next block on. With dip the sound fades out
// and in again on the way, as when another preset is loaded; without it the
// slots that the chains share carry on.
func (e *Engine) Use(c *Chain, dip bool) { e.next.Store(&change{c, dip}) }

// Quiet reports whether every block switched off in the chain to play has
// faded out.
func (e *Engine) Quiet() bool {
	n := e.next.Load()
	return n == nil || n.chain.quiet()
}

func (e *Engine) Bypass(on bool) { e.bypass.Store(on) }

// Mute silences the output, for the tuner.
func (e *Engine) Mute(on bool) { e.mute.Store(on) }

func (e *Engine) SetTempo(bpm float32) { e.tempo.Store(math.Float32bits(bpm)) }

// Faults counts the blocks in which the chain made a number that is not one.
func (e *Engine) Faults() uint64 { return e.faults.Load() }

// Run takes a block of frames, left and right after each other with the
// sample in the high bits, and puts the sound back in both channels. listen
// gets the input first.
func (e *Engine) Run(frames []int32, listen func([]float32)) {
	defer e.measure(time.Now(), len(frames)/2)
	dsp.FlushDenormals()
	n := min(len(frames)/2, MaxFrames)
	x, dry := e.x[:n], e.dry[:n]
	for i := range x {
		x[i] = float32(frames[2*i]) * (1.0 / (1 << 31))
	}
	listen(x)
	for _, v := range x {
		e.loudest = max(e.loudest, v, -v)
	}
	copy(dry, x)
	target := float32(1)
	if next := e.next.Load(); next != nil && next.chain != e.playing {
		if !next.dip || e.level == 0 {
			e.playing = next.chain
		} else {
			target = 0
		}
	}
	e.ctx.Tempo = math.Float32frombits(e.tempo.Load())
	if e.playing != nil {
		e.playing.Process(x, &e.ctx)
	}
	wet, volume := float32(1), float32(1)
	if e.bypass.Load() {
		wet = 0
	}
	if e.mute.Load() {
		volume = 0
	}
	const step = 1.0 / fade
	fault := false
	for i := range x {
		e.level = towards(e.level, target, step)
		e.wet = towards(e.wet, wet, step)
		e.volume = towards(e.volume, volume, step)
		y := x[i]
		if y != y || y > 1e4 || y < -1e4 {
			y, fault = 0, true
		}
		y = curve(e.volume) * (dry[i] + curve(e.wet)*(curve(e.level)*y-dry[i]))
		s := int32(limit(y) * (1 << 31))
		frames[2*i], frames[2*i+1] = s, s
	}
	if fault {
		e.faults.Add(1)
	}
}

// measure keeps how much of the time that a block lasts the engine took.
func (e *Engine) measure(start time.Time, n int) {
	share := float32(time.Since(start)) / float32(time.Second) * Rate / float32(n)
	e.mean += 0.01 * (share - e.mean)
	if e.read.Swap(false) {
		e.most, e.loudest = 0, 0
	}
	e.most = max(e.most, share)
	e.input.Store(math.Float32bits(e.loudest))
	e.load.Store(uint64(e.mean*1e4)<<32 | uint64(e.most*1e4))
}

// Load returns the share of the time of a block that the engine takes, on
// average and at most, from 0 to 1. Reading it starts the most again.
func (e *Engine) Load() (mean, most float32) {
	v := e.load.Load()
	e.read.Store(true)
	return float32(v>>32) / 1e4, float32(uint32(v)) / 1e4
}

// Input returns the loudest input since Load was last read, from 0 to 1.
func (e *Engine) Input() float32 { return math.Float32frombits(e.input.Load()) }

func towards(v, target, step float32) float32 {
	if v < target {
		return min(v+step, target)
	}
	return max(v-step, target)
}

// limit leaves the sound alone up to -1 dB and bends what is louder smoothly
// towards full scale, which it never reaches.
func limit(y float32) float32 {
	const knee, room = 0.89, 0.11
	if y > knee {
		return knee + room*dsp.Tanh((y-knee)/room)*0.999
	}
	if y < -knee {
		return -knee - room*dsp.Tanh((-y-knee)/room)*0.999
	}
	return y
}
