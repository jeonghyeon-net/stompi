package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "flanger", Title: "Flanger", Group: "modulation",
		About: "From a slow whoosh to a metal pipe",
		New:   func() Block { return wide(newFlanger()) },
		Params: []Param{
			sweepRate(0.02, 10, 0.25),
			sweepSync,
			percentKnob("depth", "Depth", 0, 70),
			{Name: "delay", Title: "Delay", Unit: "ms", Min: 0.2, Max: 10, Default: 1, Log: true},
			{Name: "feedback", Title: "Feedback", Unit: "%", Min: -95, Max: 95, Default: 85},
			lowCutKnob(100),
			switchKnob("polarity", "Polarity", 0, "plus", "minus"),
			spreadKnob(25),
			percentKnob("mix", "Mix", 0, 50),
		}})
}

// flanger mixes the sound with a copy a few milliseconds late, which cuts
// notches in a comb; a triangle sweeps the delay in octaves, so that the
// notches move evenly, as in J. O. Smith, "Physical Audio Signal
// Processing", Flanging. The copy is fed back through a DC blocker and a soft
// clipper, which keeps the loop from running away, and has no lows below the
// low cut, so that a bass keeps its bottom.
type flanger struct {
	lfo    lfo
	knobs  eased
	octave creep // of the delay in frames
	sides  [2]struct {
		line  *signal.Delay
		at    slide
		low   signal.OnePole
		block signal.OffsetBlocker
		fb    slide
		mix   mixer
	}
}

// longest is the most delay a flanger sweeps to, in frames: 20 ms.
const longest = Rate / 50

func newFlanger() *flanger {
	f := &flanger{lfo: newLFO(0.25)}
	for s := range f.sides {
		f.sides[s].line = signal.NewDelay(longest + 4)
	}
	return f
}

func (f *flanger) ProcessStereo(l, r, p []float32, c *Context) {
	hz := sweepTarget(p[0], p[1], c)
	for len(l) > 0 {
		n := min(len(l), span)
		phase, k := f.lfo.span(hz, n), f.knobs.span(p)
		octave := f.octave.span(signal.Log2(p[3] * Rate / 1000))
		fb := k[4] / 100
		// the peaks grow with the feedback, more than the notches take away
		mix := k[8] / 100
		level := 1 + min(2*mix, 1)*(0.6-0.7*max(fb, -fb))
		dry, wet := level*(1-mix), level*mix*(1-2*k[6])
		for s, x := range [2][]float32{l[:n], r[:n]} {
			side := &f.sides[s]
			// a full sweep spans three octaves each way
			d := signal.Exp2(octave + float32(s)*k[7]/140 + 3*k[2]/100*signal.Triangle(phase+float32(s)*k[7]/200))
			// the line holds frames up to the last, one before this
			side.at.to(min(d, longest)-1, n)
			side.fb.to(fb, n)
			side.mix.to(dry, wet, n)
			side.low.Tune(k[5])
			for i, v := range x {
				_, y := side.low.Process(side.line.Read(side.at.next()))
				side.line.Write(v + side.fb.next()*signal.Tanh(side.block.Process(y)))
				x[i] = side.mix.next(v, y)
			}
		}
		l, r = l[n:], r[n:]
	}
}
