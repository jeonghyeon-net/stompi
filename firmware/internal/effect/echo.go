package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// The parts that the delays share.

// echoKnobs are the knobs of a delay: these four first, then its own.
func echoKnobs(milliseconds, feedback, mix float32, own ...Parameter) []Parameter {
	return append([]Parameter{
		{Name: "time", Title: "Time", Unit: "ms", Min: 20, Max: 2000, Default: milliseconds, Log: true},
		sweepSync,
		percentKnob("feedback", "Feedback", 0, feedback),
		percentKnob("mix", "Mix", 0, mix),
	}, own...)
}

func cutKnobs(low, high float32, own ...Parameter) []Parameter {
	return append([]Parameter{
		lowCutKnob("low", guitarLow, 1500, low),
		highCutKnob("high", 500, guitarHigh, high),
	}, own...)
}

// longestDelay is the most seconds of the time knob, and of a synced time,
// halved until it fits.
const longestDelay = 2.0

// newLine makes a line for a number of the longest delays, and what moves.
func newLine(times float32) *signal.Delay {
	return signal.NewDelay(int((times*longestDelay + 0.4) * Rate))
}

// noteTime returns the frames of a time in milliseconds, or of a note.
func noteTime(milliseconds, sync float32, context *Context) float32 {
	seconds := milliseconds / 1000
	if s := Seconds(sync, context); s > 0 {
		for s > longestDelay {
			s /= 2
		}
		seconds = s
	}
	return min(max(seconds, 0.002), longestDelay) * Rate
}

// echo follows the first four knobs. Repeats may go on for as long as someone
// plays, but 5 s after the last sound they begin to die away, whatever the
// feedback, so that nothing rings on for ever.
type echo struct {
	rest
	time               float32 // frames, where the knob is
	gain, wetTo, dryTo float32
	feedback, wet, dry signal.Smooth
	silent             int     // frames since the last sound came in
	loud               float32 // the most that was heard of the repeats
	came, repeated     float32 // power of the guitar and of the repeats in this block
	restraint          restraint
	allowed            float32 // what the restraint lets through, if not 2
	started            bool
}

// asleep starts a block of frames, and reports whether there is nothing to do.
func (e *echo) asleep(left, right, knobs []float32, context *Context) bool {
	first := e.rest.asleep(left)
	in := e.in
	if e.rest.asleep(right) && first {
		return true
	}
	e.in, e.loud = max(e.in, in), 0
	if e.silent += len(left); e.in > 0.002 {
		e.silent = 0
	}
	e.time = noteTime(knobs[0], knobs[1], context)
	e.gain = 0.98 * knobs[2] / 100
	if late := min(float32(e.silent)/(5*Rate)-1, 1); late > 0 {
		// down to a loss of 60 dB in 10 s, and more for what a loop adds
		e.gain = min(e.gain, 1.2+late*(0.75*signal.Exp2(-9.966*e.time/(10*Rate))-1.2))
	}
	e.wetTo, e.dryTo = balance(knobs[3])
	// near the end of the feedback they pile up for ever
	high := min(e.gain, 1)
	high *= high
	most := 2 / (1 + 2*high*high)
	if e.allowed > 0 {
		most = min(e.allowed, most)
	}
	if e.started && most > e.restraint.most { // what has piled up is still there
		most = e.restraint.most + float32(len(left))/(2*Rate)*(most-e.restraint.most)
	}
	e.restraint.most = most
	if !e.started {
		e.started, e.restraint.press = true, 1
		e.feedback.Value, e.wet.Value, e.dry.Value = e.gain, e.wetTo, e.dryTo
	}
	return false
}

// preamplifier drives the sound into a delay, louder for more drive but by less. It
// bends by x/√(1+x²), at twice the rate; the mean of that from one frame a to
// the next b, which keeps aliases away as the clippers of signal do, is
// (a+b)/(√(1+a²)+√(1+b²)). A bias bends one side more than the other.
type preamplifier struct {
	twice     signal.Twice
	doubled   [2 * MaxFrames]float32
	driven    [MaxFrames]float32
	gain      signal.Smooth
	bias      float32
	was, root float32
}

func newPreamplifier(bias float32) preamplifier {
	return preamplifier{gain: signal.Smooth{Value: 1}, bias: bias, was: bias, root: root(bias)}
}

func root(sample float32) float32 { return float32(math.Sqrt(float64(1 + sample*sample))) }

// drive returns a block, driven.
func (a *preamplifier) drive(samples []float32, gain float32) []float32 {
	driven, doubled := a.driven[:len(samples)], a.doubled[:2*len(samples)]
	var levels [MaxFrames]float32
	for i, v := range samples {
		g := a.gain.Next(gain)
		driven[i], levels[i] = g*v, 0.1+0.9/g
	}
	a.twice.Up(doubled, driven)
	was, last, rest := a.was, a.root, a.bias/root(a.bias)
	for i, v := range doubled {
		v += a.bias
		r := root(v)
		doubled[i] = (v+was)/(r+last) - rest
		was, last = v, r
	}
	a.was, a.root = was, last
	a.twice.Down(driven, doubled)
	for i := range driven {
		driven[i] *= levels[i]
	}
	return driven
}

// rasp bends what comes out of a driven delay, where no filter dulls it again.
type rasp struct{ drive signal.Smooth }

func (r *rasp) next(sample, gain float32) float32 {
	drive := r.drive.Next(0.6 * sqrt(gain))
	return signal.Tanh(drive*sample) / sqrt(max(drive, 0.1))
}

// back returns the gain of the feedback, a frame on.
func (e *echo) back() float32 { return e.feedback.Next(e.gain) }

// mix returns a frame of the sound with its repeats.
func (e *echo) mix(in, output float32) float32 {
	e.loud = max(e.loud, output, -output)
	e.came += in * in
	e.repeated += output * output
	return overlapping(e.dry.Next(e.dryTo)*in, e.wet.Next(e.wetTo*e.restraint.press)*output)
}

// mixStereo is mix for both sides.
func (e *echo) mixStereo(left, right, wetLeft, wetRight float32) (float32, float32) {
	e.loud = max(e.loud, wetLeft, -wetLeft, wetRight, -wetRight)
	e.came += 0.5 * (left*left + right*right)
	e.repeated += 0.5 * (wetLeft*wetLeft + wetRight*wetRight)
	dry, wet := e.dry.Next(e.dryTo), e.wet.Next(e.wetTo*e.restraint.press)
	return overlapping(dry*left, wet*wetLeft), overlapping(dry*right, wet*wetRight)
}

// overlapping adds repeats to the dry sound. It bends what is louder than 4 dB below
// full scale, so that the sum stays 1 dB below it, or below a dry sound that is louder
// than that on its own.
func overlapping(dry, wet float32) float32 {
	scale := max(1, dry, -dry)
	free, room := 0.6*scale, 0.28*scale
	sum := dry + wet
	if sum > free {
		return free + room*signal.Tanh((sum-free)/room)
	}
	if sum < -free {
		return room*signal.Tanh((sum+free)/room) - free
	}
	return sum
}

// update ends a block of frames. After 10 s no head finds anything but silence.
func (e *echo) update(frames int) {
	e.restraint.follow(e.came, e.wetTo*e.wetTo*e.repeated, e.in > 0.002, frames)
	e.came, e.repeated = 0, 0
	e.rest.update(e.loud, frames, 10*Rate)
}

// restraint keeps repeats that pile up from getting much louder than the guitar was of late.
type restraint struct {
	most         float32 // their power, as a multiple of that of the guitar
	came, stayed float32
	press        float32 // the gain that the repeats need
}

func (r *restraint) follow(came, stayed float32, playing bool, frames int) {
	part := float32(frames) / (0.3 * Rate)
	r.stayed += part * (stayed - r.stayed)
	if came > r.came {
		r.came += part * (came - r.came)
	} else if playing {
		r.came += part / 60 * (came - r.came)
	}
	if r.press = 1; r.stayed > r.most*r.came {
		r.press = sqrt(r.most * r.came / r.stayed)
	}
}

// tuned follows the knob of a frequency, a block of frames at a time, evenly in
// octaves.
type tuned struct{ octave, frequency float32 }

func (t *tuned) next(frequency float32) float32 {
	o := signal.Log2(frequency)
	if t.frequency == 0 {
		t.octave = o
	}
	t.octave += 0.1 * (o - t.octave)
	t.frequency = signal.Exp2(t.octave)
	return t.frequency
}

// cuts are the filters of a loop, which take away more with every repeat.
type cuts struct {
	low, high   signal.StateVariable
	least, most tuned
}

func (f *cuts) tune(low, high float32) {
	f.low.Tune(f.least.next(loosened(low, guitarLow, 10)), 0.707)
	f.high.Tune(f.most.next(loosened(high, guitarHigh, 22000)), 0.707)
}

func (f *cuts) cut(sample float32) float32 {
	_, _, sample = f.low.Process(sample)
	sample, _, _ = f.high.Process(sample)
	return sample
}

// ago reads a line between frames, counting from the frame to be written next.
func ago(line *signal.Delay, frames float32) float32 { return line.Read(frames - 1) }

const headFade = Rate / 25 // frames that a head takes to jump

// head reads a line some frames back. It jumps to a new place by a crossfade,
// so that the pitch stays.
type head struct {
	at, to int
	fade   float32
}

func (h *head) aim(frames float32) {
	count := int(frames + 0.5)
	if h.at == 0 {
		h.at = count
	}
	if h.fade == 0 && count != h.at {
		h.to, h.fade = count, 1.0/headFade
	}
}

func (h *head) read(line *signal.Delay) float32 {
	output := line.At(h.at)
	if h.fade > 0 {
		output += curve(h.fade) * (line.At(h.to) - output)
		if h.fade += 1.0 / headFade; h.fade >= 1 {
			h.at, h.fade = h.to, 0
		}
	}
	return output
}

// reel is a time that glides to a new one in some seconds, as the speed of a tape
// does, and bends the pitch on the way, by an octave down or a fifth up at most.
type reel struct{ at, speed float32 }

func (r *reel) next(target, seconds float32) float32 {
	if r.at == 0 {
		r.at = target
	}
	r.speed += 0.002 * (min(max((target-r.at)/(seconds*Rate), -0.5), 0.5) - r.speed)
	r.at += r.speed
	return r.at
}

// follow is a slower signal.Smooth, for what pulls at a time and so at the pitch.
func follow(smooth *signal.Smooth, target float32) float32 {
	smooth.Value += 0.0002 * (target - smooth.Value)
	return smooth.Value
}

// balance returns the gains of the wet and the dry sound for a mix in percent:
// both are full in the middle.
func balance(percent float32) (wet, dry float32) {
	m := percent / 100
	return min(1, 2*m), min(1, 2-2*m)
}

func octaves(frequency float32) float32 { return float32(math.Log2(float64(frequency))) }
func hertz(value float32) float32       { return float32(math.Exp2(float64(value))) }

// drift wanders between random values, smoothly, a new one every half a
// second or so, so that tape wow is not a plain sine.
type drift struct {
	seed                 uint32
	from, to, part, step float32
}

func (d *drift) next() float32 {
	d.part += d.step
	if d.part >= 1 || d.step == 0 {
		d.from, d.part = d.to, 0
		d.to = 2*d.random() - 1
		d.step = 1 / ((0.25 + 0.5*d.random()) * Rate)
	}
	return d.from + (d.to-d.from)*curve(d.part)
}

// random is an xor shift generator: cheap and enough for wandering.
func (d *drift) random() float32 {
	d.seed ^= d.seed << 13
	d.seed ^= d.seed >> 17
	d.seed ^= d.seed << 5
	return float32(d.seed>>8) / (1 << 24)
}

// rest lets a block with a tail stop working once its input and its output
// have been silent for a while: it forgets the dust left in its lines, which
// would otherwise sink into denormals, and costs nothing until a sound comes.
// A block whose lines hold only silence by then needs no clear.
type rest struct {
	quiet  int
	sleeps bool
	in     float32
	clear  func()
}

const dust = 1e-7 // -140 dB

// asleep reports whether the block may skip this input.
func (r *rest) asleep(samples []float32) bool {
	r.in = 0
	for _, v := range samples {
		r.in = max(r.in, v, -v)
	}
	if r.sleeps && r.in < dust {
		return true
	}
	r.sleeps = false
	return false
}

// update counts the frames in which the input and the tail, at its loudest,
// were silent, and clears the block once they reach after.
func (r *rest) update(tail float32, frames, after int) {
	if max(r.in, tail) >= dust {
		r.quiet = 0
		return
	}
	if r.quiet += frames; r.quiet >= after {
		if r.clear != nil {
			r.clear()
		}
		r.quiet, r.sleeps = 0, true
	}
}
