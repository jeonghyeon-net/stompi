package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "ladder", Title: "Ladder Filter", Group: "filter",
		About: "The fat, resonant low pass of analog synthesizers",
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
	over                              [2]signal.Twice
	doubled                           [2][2 * MaxFrames]float32
	wets                              [MaxFrames]float32
	sides                             [2]ladder
	cutoff, feedback, drive, out, wet signal.Smooth
}

func newLadderFilter() *ladderFilter {
	return &ladderFilter{motion: newMotion(), cutoff: signal.Smooth{Value: signal.Log2(500)},
		feedback: signal.Smooth{Value: 2.3}, drive: signal.Smooth{Value: 4}, out: signal.Smooth{Value: makeup(4)}, wet: signal.Smooth{Value: 1}}
}

func (f *ladderFilter) Process(x, p []float32, c *Context)          { f.play([][]float32{x}, p, c) }
func (f *ladderFilter) ProcessStereo(l, r, p []float32, c *Context) { f.play([][]float32{l, r}, p, c) }

func (f *ladderFilter) play(sides [][]float32, p []float32, c *Context) {
	rate := f.aim(p[4:], c)
	cutoff, feedback, drive := signal.Log2(p[0]), 3.9*p[1]/100, signal.Gain(p[2])
	level := makeup(drive)
	for s, x := range sides {
		f.over[s].Up(f.doubled[s][:], x)
	}
	for i := range sides[0] {
		at := f.cutoff.Next(cutoff) + 4*f.next(center(sides, i), p[4:], rate)
		tuned := tuneLadder(signal.Exp2(at), f.feedback.Next(feedback))
		in, out := f.drive.Next(drive), 1.7*f.out.Next(level)
		for s := range sides {
			pair := f.doubled[s][2*i : 2*i+2]
			for j, v := range pair {
				pair[j] = out * f.sides[s].process(in*v, tuned)
			}
		}
		f.wets[i] = f.wet.Next(p[3] / 100)
	}
	for s, x := range sides {
		mixDown(&f.over[s], x, f.doubled[s][:], f.wets[:])
	}
}
