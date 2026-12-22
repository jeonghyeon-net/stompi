package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// leveller turns the sound up and down. gains sets g to the gain of each
// frame, from both sides, which are the same slice in mono.
type leveller interface {
	gains(g, l, r, p []float32)
}

// voiced is a leveller that does more to a side than turn it up and down.
type voiced interface {
	voice(side int, x, g, p []float32)
}

// linked makes a block of a leveller that gives both sides the same gain, so
// that the image does not move.
func linked(v leveller) Block { return &link{leveller: v} }

type link struct {
	leveller
	gain [MaxFrames]float32
}

func (b *link) Process(x, p []float32, _ *Context) {
	g := b.gain[:len(x)]
	b.gains(g, x, x, p)
	b.apply(0, x, g, p)
}

func (b *link) ProcessStereo(l, r, p []float32, _ *Context) {
	g := b.gain[:len(l)]
	b.gains(g, l, r, p)
	b.apply(0, l, g, p)
	b.apply(1, r, g, p)
}

func (b *link) apply(side int, x, g, p []float32) {
	if v, ok := b.leveller.(voiced); ok {
		v.voice(side, x, g, p)
		return
	}
	for i := range x {
		x[i] *= g[i]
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
func louder(l, r float32) float32 { return max(l, -l, r, -r) }

// decibels returns a level in dB, -120 at the least.
func decibels(x float32) float32 { return 6.0206 * signal.Log2(max(x, 1e-6)) }

// fromDecibels is signal.DB, cheap enough for every frame.
func fromDecibels(db float32) float32 { return signal.Exp2(db * (1 / 6.0206)) }

// ride follows the peaks of a wave, down at the release, and returns them in dB.
func ride(peak *float32, x, release float32) float32 {
	*peak = max(x, *peak-release**peak)
	return decibels(*peak)
}

// pace returns the step of a frame towards a target that gets 63% of the way
// in ms.
func pace(ms float32) float32 { return 1 - float32(math.Exp(-1000/float64(ms*Rate))) }

// awake falls from 1 at -54 dB to 0 at -72 dB: what makes quiet sounds louder
// leaves the hiss of a guitar at rest alone.
func awake(db float32) float32 { return min(max((db+72)/18, 0), 1) }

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

// detector follows a level or a cut up at the attack and down at the release,
// each on its own: the "smooth decoupled" peak detector of Giannoulis,
// Massberg and Reiss, "Digital dynamic range compressor design: a tutorial
// and analysis" (Journal of the AES, 2012).
type detector struct{ held, now float32 }

func (f *detector) next(x, attack, release float32) float32 {
	f.held = max(x, f.held+release*(x-f.held))
	f.now += attack * (f.held - f.now)
	return f.now
}
