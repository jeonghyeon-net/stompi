package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "panner", Title: "Auto Pan", Group: "modulation",
		About: "Moves the sound from side to side",
		New:   func() Block { return wide(newPanner()) },
		Params: []Param{
			sweepRate(0.05, 15, 0.8),
			sweepSync,
			percentKnob("depth", "Depth", 0, 100),
			switchKnob("shape", "Shape", 0, "sine", "triangle", "square", "random"),
			percentKnob("orbit", "Orbit", 0, 60),
			percentKnob("shade", "Shade", 0, 60),
		}})
}

// panner moves the sound from side to side at an even power. Orbit takes it
// around the listener instead: behind, it is quieter and darker. Shade is
// what the head does: the far ear hears the sound darker and later.
type panner struct {
	lfo   lfo
	knobs eased
	dice  dice
	last  float32    // phase
	aim   [2]float32 // of the random shape
	at    [2]float32 // to the side and behind
	sides [2]struct {
		line            *signal.Delay
		low             signal.Allpass
		at, tone, level slide
	}
}

func newPanner() *panner {
	a := &panner{lfo: newLFO(0.8)}
	for s := range a.sides {
		a.sides[s].line = signal.NewDelay(64)
	}
	return a
}

func (a *panner) ProcessStereo(l, r, p []float32, c *Context) {
	hz := sweepTarget(p[0], p[1], c)
	for len(l) > 0 {
		n := min(len(l), span)
		phase, k := a.lfo.span(hz, n), a.knobs.span(p)
		if phase < a.last {
			a.aim = [2]float32{a.dice.next(), a.dice.next()}
		}
		a.last = phase
		for i := range a.at {
			turn := phase + float32(i)/4
			at := signal.Sine(turn)
			switch choice(p[3], 4) {
			case 1:
				at = signal.Triangle(turn)
			case 2:
				at = 1
				if turn >= 0.5 && turn < 1 {
					at = -1
				}
			case 3:
				at = a.aim[i]
			}
			// the edges take some 4 ms
			a.at[i] += 0.08 * (at - a.at[i])
		}
		at := a.at[0] * k[2] / 100
		far := k[4] / 100 * k[2] / 100 * (0.5 - 0.5*a.at[1])
		for s, x := range [2][]float32{l[:n], r[:n]} {
			side := &a.sides[s]
			near := 0.5 - 0.5*at
			if s == 1 {
				near = 1 - near
			}
			shade := k[5] / 100 * (1 - near)
			side.at.to(1+30*shade, n)
			side.level.to(1.2*float32(math.Sqrt(float64(max(2*near, 0))))*(1+0.4*k[4]/100)*(1-0.85*far), n)
			side.tone.to(signal.AllpassGain(18000*signal.Exp2(-5*shade-4*far)), n)
			for i, v := range x {
				side.line.Write(v)
				v = side.line.Read(side.at.next())
				x[i] = 0.5 * (v + side.low.Process(v, side.tone.next())) * side.level.next()
			}
		}
		l, r = l[n:], r[n:]
	}
}

// dice makes numbers from -1 to 1 that nobody can foresee, by George
// Marsaglia's xorshift.
type dice uint32

func (z *dice) next() float32 {
	v := uint32(*z)
	if v == 0 {
		v = 2463534242
	}
	v ^= v << 13
	v ^= v >> 17
	v ^= v << 5
	*z = dice(v)
	return float32(int32(v)) / (1 << 31)
}
