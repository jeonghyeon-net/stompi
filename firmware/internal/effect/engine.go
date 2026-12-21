package effect

import (
	"math"
	"sync/atomic"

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

	playing     *Chain
	level       float32 // of the chain, which dips while it is changed
	wet, volume float32 // follow the bypass and the mute
	x, dry      [MaxFrames]float32
	ctx         Context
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
	dsp.FlushDenormals()
	n := min(len(frames)/2, MaxFrames)
	x, dry := e.x[:n], e.dry[:n]
	for i := range x {
		x[i] = float32(frames[2*i]) * (1.0 / (1 << 31))
	}
	listen(x)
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
