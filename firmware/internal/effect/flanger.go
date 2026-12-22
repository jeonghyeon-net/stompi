package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "flanger", Title: "Flanger", Group: "modulation",
		About: "From a slow whoosh to a metal pipe",
		New:   func() Block { return wide(newFlanger()) },
		Parameters: []Parameter{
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
	oscillator oscillator
	knobs      eased
	octave     creep // of the delay in frames
	sides      [2]struct {
		line     *signal.Delay
		at       slide
		low      signal.OnePole
		block    signal.OffsetBlocker
		feedback slide
		mix      mixer
	}
}

// longest is the most delay a flanger sweeps to, in frames: 20 ms.
const longest = Rate / 50

func newFlanger() *flanger {
	flanger := &flanger{oscillator: newOscillator(0.25)}
	for s := range flanger.sides {
		flanger.sides[s].line = signal.NewDelay(longest + 4)
	}
	return flanger
}

func (f *flanger) ProcessStereo(left, right, knobs []float32, context *Context) {
	frequency := sweepTarget(knobs[0], knobs[1], context)
	for len(left) > 0 {
		count := min(len(left), span)
		phase, smoothed := f.oscillator.span(frequency, count), f.knobs.span(knobs)
		octave := f.octave.span(signal.Log2(knobs[3] * Rate / 1000))
		feedback := smoothed[4] / 100
		// the peaks grow with the feedback, more than the notches take away
		mix := smoothed[8] / 100
		level := 1 + min(2*mix, 1)*(0.6-0.7*max(feedback, -feedback))
		dry, wet := level*(1-mix), level*mix*(1-2*smoothed[6])
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &f.sides[s]
			// a full sweep spans three octaves each way
			d := signal.Exp2(octave + float32(s)*smoothed[7]/140 + 3*smoothed[2]/100*signal.Triangle(phase+float32(s)*smoothed[7]/200))
			// the line holds frames up to the last, one before this
			side.at.to(min(d, longest)-1, count)
			side.feedback.to(feedback, count)
			side.mix.to(dry, wet, count)
			side.low.Tune(smoothed[5])
			for i, v := range samples {
				_, y := side.low.Process(side.line.Read(side.at.next()))
				side.line.Write(v + side.feedback.next()*signal.Tanh(side.block.Process(y)))
				samples[i] = side.mix.next(v, y)
			}
		}
		left, right = left[count:], right[count:]
	}
}
