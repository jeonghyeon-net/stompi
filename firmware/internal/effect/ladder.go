package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/dsp"

func init() {
	register(&Kind{Name: "ladder", Title: "Ladder Filter", Group: "filter",
		About: "The fat, resonant low pass of analog synths",
		New:   func() Block { return newLadderFilter() },
		Params: append([]Param{
			hzKnob("cutoff", "Cutoff", 60, 8000, 500),
			percentKnob("resonance", "Resonance", 0, 60),
			{Name: "drive", Title: "Drive", Unit: "dB", Min: 0, Max: 36, Default: 12},
			percentKnob("mix", "Mix", 0, 100),
		}, motionKnobs(45, 300, 40, 0.5)...)})
}

// ladderFilter is the round, thick low pass of old synthesizers, 24 dB an
// octave, at twice the rate since it drives. The envelope and the LFO move
// it by up to four octaves.
type ladderFilter struct {
	motion
	over                              [2]dsp.Oversampler
	sides                             [2]ladder
	cutoff, feedback, drive, out, wet dsp.Smooth
}

func newLadderFilter() *ladderFilter {
	return &ladderFilter{motion: newMotion(), cutoff: dsp.Smooth{Value: dsp.Log2(500)},
		feedback: dsp.Smooth{Value: 2.3}, drive: dsp.Smooth{Value: 4}, out: dsp.Smooth{Value: makeup(4)}, wet: dsp.Smooth{Value: 1}}
}

func (f *ladderFilter) Process(x, p []float32, c *Context)          { f.play([][]float32{x}, p, c) }
func (f *ladderFilter) ProcessStereo(l, r, p []float32, c *Context) { f.play([][]float32{l, r}, p, c) }

func (f *ladderFilter) play(sides [][]float32, p []float32, c *Context) {
	rate := f.aim(p[4:], c)
	cutoff, feedback, drive := dsp.Log2(p[0]), 3.9*p[1]/100, dsp.DB(p[2])
	level := makeup(drive)
	for i := range sides[0] {
		at := f.cutoff.Next(cutoff) + 4*f.motion.next(center(sides, i), p[4:], rate)
		tuned := tuneLadder(dsp.Exp2(at), f.feedback.Next(feedback))
		in, out, wet := f.drive.Next(drive), f.out.Next(level), f.wet.Next(p[3]/100)
		for s, x := range sides {
			u, v := f.over[s].Up(x[i])
			u, v = f.sides[s].process(in*u, tuned), f.sides[s].process(in*v, tuned)
			x[i] = blend(x[i], 1.7*out*f.over[s].Down(u, v), wet)
		}
	}
}
