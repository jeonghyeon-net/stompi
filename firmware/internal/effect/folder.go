package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "folder", Title: "Wave Folder", Group: "drive",
		About: "Folds the wave back on itself, like a synthesizer",
		New:   func() Block { return &folder{} },
		Params: driveParams(percentKnob("fold", "Fold", 0, 80), percentKnob("symmetry", "Symmetry", 0, 35),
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

func (f *folder) Process(x, p []float32, _ *Context) {
	f.tone.aim(signal.HighShelf, 2500, 0.6, 0.36*p[3]-12)
	f.pure.aim(signal.LowPass, 2600, 0.7071, 0)
	f.part(x, p)
	filtered(x, &f.pure)
	f.gain.Scale(x, turned(p[0], 1.5, 27))
	v := f.up(x)
	f.off.add(v, 0.015*p[1])
	f.folds[0].Process(v)
	f.off.take(v, signal.Sin(f.off.at))
	want := choice(p[2], 3)
	for i := range f.swap.turn(want) {
		for j := range v {
			v[j] *= 3
		}
		f.folds[i+1].Process(v)
	}
	f.down(x, v)
	f.swap.fade(x, want, [3]float32{-13, -18.5, -21}[f.swap.now])
	filtered(x, &f.tone)
	f.join(x, p, -12)
}
