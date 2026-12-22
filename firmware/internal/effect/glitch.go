package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "glitch", Title: "Glitch", Group: "pitch",
		About: "Chops, flips and throws around what you play, in time",
		New:   func() Block { return wide(newGlitch()) },
		Parameters: []Parameter{
			sweepRate(0.5, 12, 4),
			{Name: "sync", Title: "Sync", Choices: Notes, Max: float32(len(Notes) - 1), Default: 8},
			percentKnob("chance", "Chance", 0, 55),
			switchKnob("what", "What", 0, "everything", "repeats", "octaves", "backwards", "tape stops"),
			Parameter{Name: "pieces", Title: "Pieces", Min: 2, Max: 16, Default: 4, Log: true}.with("what", 0, 1, 2),
			percentKnob("spread", "Spread", 0, 50),
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// glitch throws dice at each step of the beat. Most steps go by as they are played;
// the others play the last moment again: over and over, an octave up or down,
// backwards, or slowing down until it stands still.
type glitch struct {
	line      [2]*signal.Delay
	clock     oscillator
	dice      dice
	now, last glitched
	fade      float32
	wet       signal.Smooth
}

// glitched is what happens in a step.
type glitched struct {
	what   int
	at     float32 // frames into it
	length float32
	piece  float32
	gain   [2]float32
}

const (
	straight = iota
	repeated
	higher
	lower
	backwards
	stopping
)

func newGlitch() *glitch {
	glitch := &glitch{clock: newOscillator(4), wet: signal.Smooth{Value: 1}, dice: 77}
	for s := range glitch.line {
		glitch.line[s] = newLine(2.2)
	}
	return glitch
}

// from returns how many frames ago the sound was that is heard now, and how loud it
// is at the edges of its pieces.
func (g *glitched) from() (ago, level float32) {
	at, long := g.at, g.piece
	switch g.what {
	case backwards:
		return 2*at + 1, 1
	case stopping:
		part := min(at/g.length, 1)
		return 0.5*at*part + 1, 1 - part*part*part
	case higher:
		long *= 0.5
	case lower:
		// half as fast, it needs only half of the last step
		return 0.5*g.length + 0.5*at + 1, 1
	}
	into := at - long*float32(int(at/long))
	level = curve(min(into, long-into, edge) / edge)
	if g.what == higher {
		return at + g.piece - 2*into + 1, level
	}
	return at + g.piece - into + 1, level
}

// play returns what is heard of a step while a and b come in.
func (g *glitch) play(step *glitched, a, b float32) (left, right float32) {
	if step.what == straight {
		return a, b
	}
	ago, level := step.from()
	step.at++
	return level * step.gain[0] * g.line[0].Read(ago), level * step.gain[1] * g.line[1].Read(ago)
}

// next throws the dice for a step.
func (g *glitch) next(knobs []float32, length float32) glitched {
	next := glitched{length: length}
	if 50+50*g.dice.next() >= knobs[2] {
		return next
	}
	next.what = 1 + int(2.4999*(1+g.dice.next()))
	switch choice(knobs[3], 5) {
	case 1:
		next.what = repeated
	case 2:
		next.what = higher
		if g.dice.next() < 0 {
			next.what = lower
		}
	case 3:
		next.what = backwards
	case 4:
		next.what = stopping
	}
	pieces := knobs[4]
	if g.dice.next() < 0 && pieces > 3 {
		pieces *= 0.5
	}
	next.piece = max(length/float32(int(pieces+0.5)), 4*edge)
	place := knobs[5] / 100 * g.dice.next()
	next.gain = [2]float32{min(1, 1-place), min(1, 1+place)}
	return next
}

func (g *glitch) ProcessStereo(left, right, knobs []float32, context *Context) {
	rate := sweepTarget(knobs[0], knobs[1], context)
	for i, a := range left {
		b := right[i]
		g.line[0].Write(a)
		g.line[1].Write(b)
		before := g.clock.Phase
		if g.clock.next(rate) < before {
			g.last, g.now, g.fade = g.now, g.next(knobs, min(Rate/g.clock.frequency.Value, Rate)), 0
		}
		x, y := g.play(&g.now, a, b)
		if g.fade < 1 {
			part := curve(g.fade)
			before, beside := g.play(&g.last, a, b)
			x, y = blend(before, x, part), blend(beside, y, part)
			g.fade += 1.0 / edge
		}
		wet := g.wet.Next(knobs[6] / 100)
		left[i], right[i] = blend(a, x, wet), blend(b, y, wet)
	}
}
