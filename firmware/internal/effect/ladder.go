package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "ladder", Title: "Ladder Filter", Group: "filter",
		About: "The fat, resonant low pass of analog synthesizers",
		New:   func() Block { return newLadderFilter() },
		Parameters: append([]Parameter{
			frequencyKnob("cutoff", "Cutoff", 60, 8000, 250),
			percentKnob("resonance", "Resonance", 0, 85),
			{Name: "drive", Title: "Drive", Unit: "dB", Min: 0, Max: 36, Default: 22},
			percentKnob("mix", "Mix", 0, 100),
		}, motionKnobs(40, 10, 300, 75, 0.45)...)})
}

// ladderFilter is the round, thick low pass of old synthesizers, 24 dB an
// octave, at twice the rate since it drives. The envelope and the oscillator move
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
	return &ladderFilter{motion: newMotion(), cutoff: signal.Smooth{Value: signal.Log2(250)},
		feedback: signal.Smooth{Value: 3.3}, drive: signal.Smooth{Value: 12.6}, out: signal.Smooth{Value: makeup(12.6)}, wet: signal.Smooth{Value: 1}}
}

func (f *ladderFilter) Process(samples, knobs []float32, context *Context) {
	f.play([][]float32{samples}, knobs, context)
}
func (f *ladderFilter) ProcessStereo(left, right, knobs []float32, context *Context) {
	f.play([][]float32{left, right}, knobs, context)
}

func (f *ladderFilter) play(sides [][]float32, knobs []float32, context *Context) {
	rate := f.aim(knobs[4:], context)
	cutoff, feedback, drive := signal.Log2(knobs[0]), 3.9*knobs[1]/100, signal.Gain(knobs[2])
	level := makeup(drive)
	for s, samples := range sides {
		f.over[s].Up(f.doubled[s][:], samples)
	}
	for i := range sides[0] {
		heard := center(sides, i)
		at := f.cutoff.Next(cutoff) + 4*(f.next(heard, knobs[4:], rate)+f.lift())
		tuned := tuneLadder(signal.Exp2(at), f.feedback.Next(feedback))
		in, out := f.drive.Next(drive), 1.8*f.out.Next(level)*lifelike(audible(f.loud.next(heard)))
		for s := range sides {
			pair := f.doubled[s][2*i : 2*i+2]
			for j, v := range pair {
				pair[j] = out * f.sides[s].process(in*v, tuned)
			}
		}
		f.wets[i] = f.wet.Next(knobs[3] / 100)
	}
	for s, samples := range sides {
		mixDown(&f.over[s], samples, f.doubled[s][:], f.wets[:])
	}
}
