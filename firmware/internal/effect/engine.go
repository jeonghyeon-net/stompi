package effect

import (
	"math"
	"sync/atomic"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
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
	silent atomic.Uint64 // frames since the guitar was last played, or a sound came out
	late   atomic.Uint64
	mono   atomic.Bool
	gains  [2]atomic.Uint32 // of the input and the output, float32 bits

	crew        crew
	level       float32 // of the chain, which dips while it is changed
	wet, volume float32 // follow the bypass and the mute
	l, r, dry   [MaxFrames]float32
	gain        [2]signal.Smooth
	ctx         Context
	mean, most  float32
	loudest     float32
}

type change struct {
	chain *Chain
	dip   bool
}

func NewEngine() *Engine {
	e := &Engine{level: 1, wet: 1, volume: 1, gain: [2]signal.Smooth{{Value: 1}, {Value: 1}}}
	e.SetTempo(120)
	e.SetGains(0, 0)
	return e
}

// Use plays a chain from the next block on. With dip the sound fades out
// and in again on the way, as when another preset is loaded; without it the
// slots that the chains share carry on.
func (e *Engine) Use(c *Chain, dip bool) {
	c.remember()
	e.next.Store(&change{c, dip})
}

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

// SetMono sends the same sound, both sides added, to both outputs.
func (e *Engine) SetMono(on bool) { e.mono.Store(on) }

// SetGains sets how much louder the guitar comes in and the sound goes out,
// in dB.
func (e *Engine) SetGains(in, out float32) {
	e.gains[0].Store(math.Float32bits(signal.Gain(in)))
	e.gains[1].Store(math.Float32bits(signal.Gain(out)))
}

// Faults counts the blocks in which the chain made a number that is not one.
func (e *Engine) Faults() uint64 { return e.faults.Load() }

// Run takes a block of frames, left and right after each other with the
// sample in the high bits: the guitar is on the left. It puts the sound back
// in both channels. listen gets the input first.
func (e *Engine) Run(frames []int32, listen func([]float32)) {
	defer e.measure(time.Now(), len(frames)/2)
	signal.FlushDenormals()
	n := min(len(frames)/2, MaxFrames)
	l, r, dry := e.l[:n], e.r[:n], e.dry[:n]
	in, out := math.Float32frombits(e.gains[0].Load()), math.Float32frombits(e.gains[1].Load())
	for i := range l {
		l[i] = float32(frames[2*i]) * (1.0 / (1 << 31))
	}
	listen(l)
	var peak float32
	for i, v := range l {
		peak = max(peak, v, -v)
		l[i] *= e.gain[0].Next(in)
	}
	e.loudest = max(e.loudest, peak)
	copy(dry, l)
	target := float32(1)
	next := e.next.Load()
	changed := next != nil && next.chain != e.crew.chain
	// a chain may also become slower while it plays, by a knob
	if changed || next != nil && (e.level < 1 || e.crew.blocks%timed == 0) {
		block := time.Duration(n) * time.Second / Rate
		p := next.chain.plan(block)
		switch {
		case !changed && next.chain.slowest(e.crew.plan)-next.chain.slowest(p) < block/5:
		case e.level == 0:
			e.crew.take(next.chain, p)
			e.crew.cold = true
		case changed && !next.dip && p.stages == 1 && e.crew.stages <= 1 && !next.chain.heavy():
			e.crew.take(next.chain, p)
		default:
			target = 0
		}
	}
	if e.crew.cold {
		target = 0
	}
	const step = 1.0 / fade
	if level := e.level; level < 1 || target < 1 {
		// what stands still meanwhile must not hear a jump
		for i := range l {
			level = towards(level, target, step)
			l[i] *= curve(level)
		}
	}
	e.ctx.Tempo = math.Float32frombits(e.tempo.Load())
	stereo := e.crew.chain != nil && e.crew.process(l, r, &e.ctx)
	if !stereo {
		copy(r, l)
	} else if e.mono.Load() {
		for i := range l {
			l[i] = 0.5 * (l[i] + r[i])
		}
		copy(r, l)
	}
	wet, volume := float32(1), float32(1)
	if e.bypass.Load() {
		wet = 0
	}
	if e.mute.Load() {
		volume = 0
	}
	fault := false
	for i := range l {
		e.level = towards(e.level, target, step)
		e.wet = towards(e.wet, wet, step)
		e.volume = towards(e.volume, volume, step)
		chain, effects := curve(e.level), curve(e.wet)
		master := curve(e.volume) * e.gain[1].Next(out)
		for side, y := range [2]float32{l[i], r[i]} {
			if y != y || y > 1e4 || y < -1e4 {
				y, fault = 0, true
			}
			y = master * (dry[i] + effects*(chain*y-dry[i]))
			peak = max(peak, y, -y)
			frames[2*i+side] = int32(limit(y) * (1 << 31))
		}
	}
	if e.silent.Add(uint64(n)); peak > played {
		e.silent.Store(0)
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
	if e.most = max(e.most, share); share > 1 {
		e.late.Add(1)
	}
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

// Late counts the blocks that took longer than they last.
func (e *Engine) Late() uint64 { return e.late.Load() }

// Crew returns how many stages the audio loop had to do for its helpers, the
// longest that it waited for one since the last call, in blocks, and how many
// blocks were silent while the cores fetched a chain.
func (e *Engine) Crew() (alone uint64, held float32, fetches uint64) {
	return e.crew.alone.Load(), float32(e.crew.held.Swap(0)) * Rate / Frames / 1e9, e.crew.fetches.Load()
}

// played is the level of a guitar that is played, however softly: -50 dBFS.
const played = 0.003

// Silence returns for how long the guitar has not been played, and nothing has
// rung on.
func (e *Engine) Silence() time.Duration {
	return time.Duration(e.silent.Load()) * time.Second / Rate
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
		return knee + room*signal.Tanh((y-knee)/room)*0.999
	}
	if y < -knee {
		return -knee - room*signal.Tanh((-y-knee)/room)*0.999
	}
	return y
}
