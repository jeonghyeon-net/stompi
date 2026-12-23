package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "panner", Title: "Auto Pan", Group: "modulation",
		About: "Flies the sound around your head",
		New:   func() Block { return wide(newPanner()) },
		Parameters: []Parameter{
			sweepRate(0.05, 15, 0.8),
			sweepSync,
			percentKnob("depth", "Depth", 0, 100),
			switchKnob("shape", "Shape", 0, "sine", "triangle", "square", "random"),
			percentKnob("orbit", "Orbit", 0, 70),
			percentKnob("shade", "Shade", 0, 80),
		}})
}

// panner moves the sound from side to side at an even power. Orbit takes it
// around the listener instead: behind, it is quieter, darker and so much later that
// one hears the pitch fall as it leaves and rise as it returns. Shade is
// what the head does: the far ear still hears the sound, but dull and late.
type panner struct {
	oscillator oscillator
	knobs      eased
	dice       dice
	last       float32    // phase
	aim        [2]float32 // of the random shape
	at         [2]float32 // to the side and behind
	sides      [2]struct {
		line            *signal.Delay
		low             signal.Allpass
		at, tone, level slide
	}
}

func newPanner() *panner {
	panner := &panner{oscillator: newOscillator(0.8)}
	for s := range panner.sides {
		panner.sides[s].line = signal.NewDelay(Rate / 50)
	}
	return panner
}

func (a *panner) ProcessStereo(left, right, knobs []float32, context *Context) {
	frequency := sweepTarget(knobs[0], knobs[1], context)
	for len(left) > 0 {
		count := min(len(left), span)
		phase, smoothed := a.oscillator.span(frequency, count), a.knobs.span(knobs)
		if phase < a.last {
			a.aim = [2]float32{a.dice.next(), a.dice.next()}
		}
		a.last = phase
		for i := range a.at {
			turn := phase + float32(i)/4
			at := signal.Sine(turn)
			switch choice(knobs[3], 4) {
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
		at := a.at[0] * smoothed[2] / 100
		orbit := smoothed[4] / 100 * smoothed[2] / 100
		far := orbit * (0.5 - 0.5*a.at[1])
		away := 0.009 * Rate * min(1, 1/a.oscillator.frequency.Value)
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &a.sides[s]
			near := 0.5 - 0.5*at
			if s == 1 {
				near = 1 - near
			}
			shade := smoothed[5] / 100 * (1 - near)
			side.at.to(1+30*shade+away*far, count)
			side.level.to(1.15*float32(math.Sqrt(float64(max(2*near, 1.5*shade))))*(1+0.5*orbit)*(1-0.5*far), count)
			side.tone.to(signal.AllpassGain(18000*signal.Exp2(-9*shade-5*far)), count)
			for i, v := range samples {
				side.line.Write(v)
				v = side.line.Read(side.at.next())
				samples[i] = 0.5 * (v + side.low.Process(v, side.tone.next())) * side.level.next()
			}
		}
		left, right = left[count:], right[count:]
	}
}

// dice makes numbers from -1 to 1 that nobody can foresee, by the xor shift of
// George Marsaglia.
type dice uint32

func (z *dice) next() float32 {
	value := uint32(*z)
	if value == 0 {
		value = 2463534242
	}
	value ^= value << 13
	value ^= value >> 17
	value ^= value << 5
	*z = dice(value)
	return float32(int32(value)) / (1 << 31)
}
