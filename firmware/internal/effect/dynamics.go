package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// leveller turns the sound up and down. gains finds the gain of each
// frame, from both sides, which are the same slice in mono.
type leveller interface {
	gains(gains, left, right, knobs []float32)
}

// voiced is a leveller that does more to a side than turn it up and down.
type voiced interface {
	voice(side int, samples, gains, knobs []float32)
}

// linked makes a block of a leveller that gives both sides the same gain, so
// that the image does not move.
func linked(leveller leveller) Block { return &link{leveller: leveller} }

type link struct {
	leveller
	gain [MaxFrames]float32
}

func (b *link) Process(samples, knobs []float32, _ *Context) {
	gains := b.gain[:len(samples)]
	b.gains(gains, samples, samples, knobs)
	b.apply(0, samples, gains, knobs)
}

func (b *link) ProcessStereo(left, right, knobs []float32, _ *Context) {
	gains := b.gain[:len(left)]
	b.gains(gains, left, right, knobs)
	b.apply(0, left, gains, knobs)
	b.apply(1, right, gains, knobs)
}

func (b *link) apply(side int, samples, gains, knobs []float32) {
	if voiced, ok := b.leveller.(voiced); ok {
		voiced.voice(side, samples, gains, knobs)
		return
	}
	for i := range samples {
		samples[i] *= gains[i]
	}
}

// ease is a Smooth that starts at its first target.
type ease struct {
	signal.Smooth
	ready bool
}

func (e *ease) next(target float32) float32 {
	if !e.ready {
		e.Value, e.ready = target, true
	}
	return e.Next(target)
}

// louder returns the level of the louder side.
func louder(left, right float32) float32 { return max(left, -left, right, -right) }

// decibels returns a level in dB, -120 at the least.
func decibels(sample float32) float32 { return 6.0206 * signal.Log2(max(sample, 1e-6)) }

// fromDecibels is signal.Gain, cheap enough for every frame.
func fromDecibels(decibels float32) float32 { return signal.Exp2(decibels * (1 / 6.0206)) }

// ride follows the peaks of a wave, down at the release, and returns them in dB.
func ride(peak *float32, sample, release float32) float32 {
	*peak = max(sample, *peak-release**peak)
	return decibels(*peak)
}

// pace returns the step of a frame towards a target that gets 63% of the way
// in milliseconds.
func pace(milliseconds float32) float32 {
	return 1 - float32(math.Exp(-1000/float64(milliseconds*Rate)))
}

// awake falls from 1 at -54 dB to 0 at -72 dB: what makes quiet sounds louder
// leaves the hiss of a guitar at rest alone.
func awake(decibels float32) float32 { return min(max((decibels+72)/18, 0), 1) }

// overshoot returns how far to turn down what is over the threshold, all in dB,
// with a soft knee. slope is 1 - 1/ratio.
func overshoot(over, slope, knee float32) float32 {
	switch {
	case 2*over >= knee:
		return slope * over
	case 2*over > -knee:
		o := over + knee/2
		return slope * o * o / (2 * knee)
	}
	return 0
}

// roof leaves a sound alone up to 0.4 and bends what is louder, so that it never
// passes 0.8.
func roof(sample float32) float32 {
	switch {
	case sample > 0.4:
		return 0.4 + 0.4*signal.Tanh(2.5*(sample-0.4))
	case sample < -0.4:
		return -0.4 + 0.4*signal.Tanh(2.5*(sample+0.4))
	}
	return sample
}

// detector follows a level or a cut up at the attack and down at the release,
// each on its own: the "smooth decoupled" peak detector of Giannoulis,
// Massberg and Reiss, "Digital dynamic range compressor design: a tutorial
// and analysis" (Journal of the AES, 2012).
type detector struct{ held, now float32 }

func (f *detector) next(sample, attack, release float32) float32 {
	f.held = max(sample, f.held+release*(sample-f.held))
	f.now += attack * (f.held - f.now)
	return f.now
}
