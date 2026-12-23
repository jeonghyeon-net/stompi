package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "flanger", Title: "Flanger", Group: "modulation",
		About: "A jet through a metal pipe",
		New:   func() Block { return wide(newFlanger()) },
		Parameters: []Parameter{
			sweepRate(0.02, 10, 0.25),
			sweepSync,
			percentKnob("depth", "Depth", 0, 80),
			{Name: "delay", Title: "Delay", Unit: "ms", Min: 0.2, Max: 10, Default: 1.2, Log: true},
			{Name: "feedback", Title: "Feedback", Unit: "%", Min: -95, Max: 95, Default: 78},
			cleanKnob(80),
			switchKnob("polarity", "Polarity", 0, "plus", "minus"),
			spreadKnob(25),
			{Name: "mix", Title: "Mix", Unit: "%", Max: 50, Default: 50}, // more has shallower notches again
		}})
}

// flanger mixes the sound with a copy a few milliseconds late, which cuts
// notches in a comb; a triangle sweeps the delay in octaves, so that the
// notches move evenly, as in J. O. Smith, "Physical Audio Signal
// Processing", Flanging. The copy is fed back through a DC blocker and a soft
// clipper, which keeps the loop from running away. What is below the clean lows
// stays as it is, so that a bass keeps its bottom.
type flanger struct {
	oscillator oscillator
	knobs      eased
	octave     creep // of the delay in frames
	sides      [2]struct {
		line     *signal.Delay
		at       slide
		split    signal.OnePole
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
		mix := smoothed[8] / 100
		level := combLevel(mix, feedback) * (1 - 0.2*mix)
		// so near to each other the lows of both add up
		level *= 1 - 0.18*mix*(1-smoothed[6])*max(5.8-octave, 0)
		dry, wet := level*(1-mix), level*mix*(1-2*smoothed[6])
		// a full sweep spans three octaves each way, less when it is fast, which would bend the pitch
		swing := 3 * smoothed[2] / 100 / float32(math.Sqrt(float64(max(f.oscillator.frequency.Value, 1))))
		spread := smoothed[7] / 100
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &f.sides[s]
			d := signal.Exp2(octave + (float32(s)-0.5)*spread*1.6 + swing*signal.Triangle(phase+0.5*float32(s)*spread))
			// the line holds frames up to the last, one before this
			side.at.to(min(d, longest)-1, count)
			side.feedback.to(feedback, count)
			side.mix.to(dry, wet, count)
			side.split.Tune(smoothed[5])
			// copies are quicker
			line, at, split, block, back, mix := side.line, side.at, side.split, side.block, side.feedback, side.mix
			for i, v := range samples {
				low, high := split.Process(v)
				y := line.Read(at.next())
				line.Write(high + back.next()*signal.Tanh(block.Process(y)))
				samples[i] = low + mix.next(high, y)
			}
			side.at, side.split, side.block, side.feedback, side.mix = at, split, block, back, mix
		}
		left, right = left[count:], right[count:]
	}
}
