package effect

import (
	"math"
	"slices"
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
	foot   atomic.Uint64    // the volume from 0 to 1, float32 bits, and above them the frames to it

	// Looper is that of the pedal. It plays in its slot of the chain, or else behind the chain,
	// where nothing that changes in the chain touches it.
	Looper *Looper
	Knobs  *Slot // of the looper behind the chain
	Clock  func() time.Time
	born   time.Time
	zero   atomic.Int64 // when the first frame was, in nanoseconds since then
	frame  int

	crew             crew
	spill            spill
	leaves           int     // the slot from which on the chain rings on once another takes its place, or -1
	level            float32 // of the chain, which dips while it is changed
	wet, volume      float32 // follow the bypass and the mute
	left, right, dry [MaxFrames]float32
	gain             [2]signal.Smooth
	treadle          float32 // the volume by foot
	walk             walk
	context          Context
	mean, most       float32
	loudest          float32
}

type change struct {
	chain *Chain
	dip   bool
}

func NewEngine() *Engine {
	looper := NewLooper()
	engine := &Engine{Looper: looper, Knobs: NewSlot(0, Find("looper"), looper, true, nil), Clock: time.Now, born: time.Now(), leaves: -1, level: 1, wet: 1, volume: 1, treadle: 1, gain: [2]signal.Smooth{{Value: 1}, {Value: 1}}}
	engine.SetTempo(120)
	engine.SetGains(0, 0)
	engine.SetVolume(1, 0)
	return engine
}

// Use plays a chain from the next block on. With dip the sound fades out
// and in again on the way, as when another preset is loaded; without it the
// slots that the chains share carry on.
func (e *Engine) Use(chain *Chain, dip bool) {
	chain.remember()
	chain.loops = slices.ContainsFunc(chain.Slots, func(slot *Slot) bool { return slot.Block == Block(e.Looper) })
	e.next.Store(&change{chain, dip})
}

func (e *Engine) Bypass(on bool) { e.bypass.Store(on) }

// Press has the looper of the pedal do something as if at a time, a moment ago.
func (e *Engine) Press(press LooperPress, at time.Time) {
	since := int64(at.Sub(e.born)) - e.zero.Load()
	e.Looper.Press(press, max(int(since*Rate/int64(time.Second)), 1))
}

// Mute silences the output, for the tuner.
func (e *Engine) Mute(on bool) { e.mute.Store(on) }

func (e *Engine) SetTempo(tempo float32) { e.tempo.Store(math.Float32bits(tempo)) }

// SetMono sends the same sound, both sides added, to both outputs.
func (e *Engine) SetMono(on bool) { e.mono.Store(on) }

// SetGains sets how much louder the guitar comes in and the sound goes out,
// in dB.
func (e *Engine) SetGains(in, out float32) {
	e.gains[0].Store(math.Float32bits(signal.Gain(in)))
	e.gains[1].Store(math.Float32bits(signal.Gain(out)))
}

// SetVolume turns the sound down with a pedal, from 1 to 0, in a time.
func (e *Engine) SetVolume(volume float32, takes time.Duration) {
	e.foot.Store(uint64(takes*Rate/time.Second)<<32 | uint64(math.Float32bits(volume)))
}

// Faults counts the blocks in which the chain made a number that is not one.
func (e *Engine) Faults() uint64 { return e.faults.Load() }

// Run takes a block of frames, left and right after each other with the
// sample in the high bits: the guitar is on the left. It puts the sound back
// in both channels. listen gets the input first.
func (e *Engine) Run(frames []int32, listen func([]float32)) {
	defer e.measure(time.Now(), len(frames)/2)
	signal.FlushDenormals()
	count := min(len(frames)/2, MaxFrames)
	left, right, dry := e.left[:count], e.right[:count], e.dry[:count]
	in, out := math.Float32frombits(e.gains[0].Load()), math.Float32frombits(e.gains[1].Load())
	for i := range left {
		left[i] = float32(frames[2*i]) * (1.0 / (1 << 31))
	}
	if e.frame == 0 {
		e.frame = Rate // there was a time before
	}
	e.zero.Store(int64(e.Clock().Sub(e.born)) - int64(e.frame)*int64(time.Second)/Rate)
	e.context.Frame, e.context.Late = e.frame, roundTrip+max(e.crew.stages-1, 0)*Frames
	e.frame += count
	listen(left)
	e.Looper.hear(left, e.context.Frame)
	var peak float32
	for i, v := range left {
		peak = max(peak, v, -v)
		left[i] *= e.gain[0].Next(in)
	}
	e.loudest = max(e.loudest, peak)
	copy(dry, left)
	target := float32(1)
	next := e.next.Load()
	changed := next != nil && next.chain != e.crew.chain
	// a chain may also become slower while it plays, by a knob
	if changed || next != nil && (e.level < 1 || e.crew.blocks%timed == 0) {
		block := time.Duration(count) * time.Second / Rate
		plan := next.chain.plan(block)
		switch {
		case !changed && next.chain.slowest(e.crew.plan)-next.chain.slowest(plan) < block/5:
		case e.level == 0:
			if target = 0; e.crew.chain.part(next.chain) {
				if e.leaves >= 0 {
					e.spill.take(e.crew.chain, e.leaves, e.context)
					e.leaves = -1
				}
				e.crew.take(next.chain, plan)
				e.crew.cold = true
				next.chain.come()
			}
		case changed && !next.dip && e.crew.loops() == next.chain.loops && plan.stages == 1 && e.crew.stages <= 1 && !next.chain.heavy() && !e.crew.chain.widens(next.chain):
			next.chain.join()
			e.crew.take(next.chain, plan)
		default:
			if target = 0; e.level == 1 && next.chain.Follows && e.crew.chain != nil {
				room := allowed - next.chain.slowest(plan)
				if e.leaves = e.crew.chain.spills(e.crew.from[max(e.crew.stages, 1)-1], room); e.leaves >= 0 {
					e.crew.chain.leave(e.leaves)
				}
			}
		}
	}
	if e.crew.cold {
		target = 0
	}
	const step = 1.0 / fade
	if level := e.level; level < 1 || target < 1 {
		// what stands still meanwhile must not hear a jump
		for i := range left {
			level = towards(level, target, step)
			left[i] *= curve(level)
		}
	}
	if e.leaves < 0 { // echoes that ring on stay as they were
		e.context.Tempo = math.Float32frombits(e.tempo.Load())
	}
	rest := e.spill.pour(count, e.leaves >= 0)
	stereo := e.crew.chain != nil && e.crew.process(left, right, &e.context)
	if !stereo {
		copy(right, left)
	}
	wet := float32(1)
	if e.bypass.Load() {
		wet = 0
	}
	fault := false
	for i := range left {
		e.level = towards(e.level, target, step)
		e.wet = towards(e.wet, wet, step)
		chain, effects := curve(e.level), curve(e.wet)
		if e.leaves >= 0 {
			chain = 1 // the end of it hears nothing more
		}
		for s, side := range [2][]float32{left, right} {
			v := chain*side[i] + rest[s][i]
			if v != v || v > 1e4 || v < -1e4 {
				v, fault = 0, true
			}
			side[i] = dry[i] + effects*(v-dry[i])
		}
	}
	if e.crew.loops() {
		e.Knobs.level = 0
	} else { // the loop fades out here before a chain takes it along
		e.Knobs.away = target == 0 && next.chain.loops
		e.Knobs.process(left, right, true, &e.context)
	}
	e.Looper.addClick(left, right)
	if e.mono.Load() {
		for i := range left {
			left[i] = 0.5 * (left[i] + right[i])
		}
		copy(right, left)
	}
	volume := float32(1)
	if e.mute.Load() {
		volume = 0
	}
	foot := e.foot.Load()
	e.treadle = e.walk.next(e.treadle, math.Float32frombits(uint32(foot)), uint32(foot>>32), count)
	out *= e.treadle
	for i := range left {
		e.volume = towards(e.volume, volume, step)
		master := curve(e.volume) * e.gain[1].Next(out)
		for side, output := range [2]float32{left[i], right[i]} {
			output *= master
			peak = max(peak, output, -output)
			frames[2*i+side] = int32(limit(output) * (1 << 31))
		}
	}
	if e.silent.Add(uint64(count)); peak > played {
		e.silent.Store(0)
	}
	if fault {
		e.spill.stop()
		e.faults.Add(1)
	}
}

// measure keeps how much of the time that a block lasts the engine took.
func (e *Engine) measure(start time.Time, count int) {
	share := float32(time.Since(start)) / float32(time.Second) * Rate / float32(count)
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

// roundTrip is how many frames a sound takes out of the pedal and back in, by the data
// sheets of the converters: two blocks and 0.9 ms.
const roundTrip = 2*Frames + 41

// played is the level of a guitar that is played, however softly: -50 dBFS.
const played = 0.003

// Silence returns for how long the guitar has not been played, and nothing has
// rung on.
func (e *Engine) Silence() time.Duration {
	return time.Duration(e.silent.Load()) * time.Second / Rate
}

// Input returns the loudest input since Load was last read, from 0 to 1.
func (e *Engine) Input() float32 { return math.Float32frombits(e.input.Load()) }

func towards(value, target, step float32) float32 {
	if value < target {
		return min(value+step, target)
	}
	return max(value-step, target)
}

// limit leaves the sound alone up to -1 dB and bends what is louder smoothly
// towards full scale, which it never reaches.
func limit(output float32) float32 {
	const knee, room = 0.89, 0.11
	if output > knee {
		return knee + room*signal.Tanh((output-knee)/room)*0.999
	}
	if output < -knee {
		return -knee - room*signal.Tanh((-output-knee)/room)*0.999
	}
	return output
}
