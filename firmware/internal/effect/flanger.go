package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/dsp"

func init() {
	register(&Kind{Name: "flanger", Title: "Flanger", Group: "modulation",
		New: func() Block { return newFlanger() },
		Params: []Param{
			sweepRate(0.02, 10, 0.3),
			sweepSync,
			percentKnob("depth", "Depth", 0, 70),
			{Name: "delay", Title: "Delay", Unit: "ms", Min: 0.2, Max: 10, Default: 1.5, Log: true},
			{Name: "feedback", Title: "Feedback", Unit: "%", Min: -95, Max: 95, Default: 50},
			percentKnob("mix", "Mix", 0, 50),
		}})
}

// flanger mixes the sound with a copy a few milliseconds late, which cuts
// notches in a comb; a triangle sweeps the delay in octaves, so that the
// notches move evenly, as in J. O. Smith, "Physical Audio Signal
// Processing", Flanging. The copy is fed back through a DC blocker and a soft
// clipper, which keeps the loop from running away.
type flanger struct {
	lfo                  lfo
	line                 *dsp.Delay
	depth, feedback, wet dsp.Smooth
	octave               float32 // of the delay in frames, gliding
	block                dsp.DCBlocker
}

// longest is the most delay a flanger sweeps to, in frames: 20 ms.
const longest = Rate / 50

func newFlanger() *flanger {
	return &flanger{lfo: newLFO(0.3), line: dsp.NewDelay(longest + 4),
		depth: dsp.Smooth{Value: 0.7}, feedback: dsp.Smooth{Value: 0.5}, wet: dsp.Smooth{Value: 0.5},
		octave: dsp.Log2(1.5 * Rate / 1000)}
}

func (f *flanger) Process(x, p []float32, c *Context) {
	hz := sweepTarget(p[0], p[1], c)
	octave := dsp.Log2(p[3] * Rate / 1000)
	for i := range x {
		phase := f.lfo.next(hz)
		f.octave += 0.0005 * (octave - f.octave)
		// a full sweep spans three octaves each way
		d := dsp.Exp2(f.octave + 3*f.depth.Next(p[2]/100)*dsp.Triangle(phase))
		// the line holds frames up to the last, one before this
		wet := f.line.Read(min(d, longest) - 1)
		fb := f.feedback.Next(p[4] / 100)
		f.line.Write(x[i] + fb*dsp.Tanh(f.block.Process(wet)))
		// the notches take away about as much as the peaks of the comb add with
		// little feedback, and less with much: this keeps the level near the dry
		x[i] = blend(x[i], wet, f.wet.Next(p[5]/100)) * (1.41 - 0.6*max(fb, -fb))
	}
}
