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

// player tells strings that ring from strings that are damped, so that what makes
// quiet sounds louder leaves the hiss of a guitar at rest alone, and that of a
// distortion before it too. A note dies slowly, and the level of the playing goes down
// with it. When the strings are damped the level falls faster, and only the hiss is
// left, until something rises over it.
type player struct {
	count          int
	power          float32
	playing, floor float32 // dB
	resting        bool
	open, share    float32
	alert          float32 // by how many dB less it may fall to be at rest
	rested, wait   int     // how many frames it is at rest, and how many it waits before it lets go
	deep           float32 // how many dB further a note may die away before it is let go
}

// glance is how many frames pass between two looks at the level.
const glance = 8

// next returns 1 while someone plays and 0 at rest.
func (p *player) next(left, right float32) float32 {
	if p.count++; p.count == glance {
		p.look(left, right)
	}
	return p.share
}

func (p *player) look(left, right float32) {
	const slow, quick = glance / (0.03 * Rate), glance / (0.001 * Rate)
	loud := louder(left, right)
	p.count = 0
	p.power += slow * (loud*loud - p.power)
	level := 3.0103 * signal.Log2(p.power+1e-12)
	if p.resting {
		p.floor = min(level, p.floor+6.0*glance/Rate)
		if p.resting = level < min(p.floor+9, p.playing-10); !p.resting {
			p.playing = level
		}
	} else {
		p.playing = max(level, p.playing-30.0*glance/Rate)
		p.resting, p.floor = level < p.playing-18+p.alert, level
	}
	open, pace := min(max((level+80+p.deep)/16, 0), 1), float32(slow)
	if p.rested += glance; !p.resting {
		p.rested = 0
	} else if p.rested > p.wait {
		open = 0
	}
	if open > p.open {
		pace = quick
	}
	p.open += pace * (open - p.open)
	p.share = p.open * p.open * p.open
}

// strikes hears the strings being struck, also over others that still ring: the bite of
// a pick rises far over what the highs were before it.
type strikes struct {
	high        signal.StateVariable
	bite, usual float32 // the usual one in dB
	rest        int     // looks until the next may come
	count       int
	ready       bool
}

// next tells whether a pick rises by jump dB at this frame.
func (s *strikes) next(left, right, jump float32) bool {
	_, _, high := s.high.Process(0.5 * (left + right))
	s.bite += (1.0 / (0.002 * Rate)) * (high*high - s.bite)
	if s.count++; s.count < glance {
		return false
	}
	s.count = 0
	return s.look(jump)
}

func (s *strikes) look(jump float32) bool {
	const floor = -80
	if !s.ready {
		s.high.Tune(3500, math.Sqrt2/2)
		s.usual, s.ready = floor, true
	}
	s.rest--
	rise := max(3.0103*signal.Log2(s.bite+1e-12), floor) - s.usual
	s.usual += glance / (0.04 * Rate) * rise
	if rise < jump || s.rest > 0 {
		return false
	}
	s.rest = Rate / 15 / glance
	return true
}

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

// pump is what a pick does to a compressor, also over strings that still ring: it opens
// it for a moment, and then presses it deeper until the release has passed.
type pump struct {
	strikes       strikes
	struck, held  float32
	open, pressed float32
	hurry         int     // frames in which another pick is a fast one
	calm, slow    float32 // 1 after slow picks, less than 0 after fast ones
}

func (p *pump) next(left, right, attack, release float32) (open, pressed float32) {
	p.struck -= attack * p.struck
	p.held -= release * p.held
	p.hurry = max(p.hurry-1, 0)
	if p.strikes.next(left, right, 9) {
		p.struck, p.held = 1, 1
		if p.hurry < Rate*3/10 { // else it is another string of the same strum
			p.calm = max(1-float32(p.hurry)/(0.08*Rate), -1.5)
			p.hurry = Rate * 2 / 5
		}
	}
	const smooth = 1.0 / (0.001 * Rate) // no click
	p.open += smooth * (p.struck - p.open)
	p.pressed += smooth * (p.held - p.pressed)
	p.slow += smooth * (p.calm - p.slow)
	return p.open, p.pressed
}
