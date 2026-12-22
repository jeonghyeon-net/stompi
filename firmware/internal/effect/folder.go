package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "folder", Title: "Wave Folder", Group: "drive",
		About: "Folds the wave back on itself, like a synthesizer",
		New:   func() Block { return &folder{} },
		Parameters: driveParameters(percentKnob("fold", "Fold", 0, 80), percentKnob("symmetry", "Symmetry", 0, 35),
			switchKnob("stages", "Stages", 1, "1", "2", "3"), percentKnob("tone", "Tone", 0, 85))})
}

// folder bends a wave back on itself instead of clipping it, as synthesizers
// of the west coast do: the louder the note, the more folds, so that it
// changes from glass to a bell to a growl and back as it dies. Each stage
// folds what the one before has folded.
type folder struct {
	drive
	gain       signal.Smooth
	off        offset
	folds      [3]signal.Fold
	swap       swap
	pure, tone section
}

func (f *folder) Process(samples, knobs []float32, _ *Context) {
	f.tone.aim(signal.HighShelf, 2500, 0.6, 0.36*knobs[3]-12)
	f.pure.aim(signal.LowPass, 2600, 0.7071, 0)
	f.part(samples, knobs)
	filtered(samples, &f.pure)
	f.gain.Scale(samples, turned(knobs[0], 1.5, 27))
	values := f.up(samples)
	f.off.add(values, 0.015*knobs[1])
	f.folds[0].Process(values)
	f.off.take(values, signal.Sin(f.off.at))
	want := choice(knobs[2], 3)
	for i := range f.swap.turn(want) {
		for j := range values {
			values[j] *= 3
		}
		f.folds[i+1].Process(values)
	}
	f.down(samples, values)
	f.swap.fade(samples, want, [3]float32{-13, -18.5, -21}[f.swap.now])
	filtered(samples, &f.tone)
	f.join(samples, knobs, -12)
}
