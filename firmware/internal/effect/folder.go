package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "folder", Title: "Wave Folder", Group: "drive",
		About: "Folds the wave back on itself, like a synthesizer",
		New:   newFolder,
		Parameters: driveParameters(percentKnob("fold", "Fold", 0, 75), percentKnob("symmetry", "Asymmetry", 0, 35),
			switchKnob("stages", "Stages", 1, "1", "2", "3"), percentKnob("tone", "Tone", 0, 84))})
}

// folder bends a wave back on itself instead of clipping it, as synthesizers
// of the west coast do: the louder the note, the more folds, so that it
// changes from glass to a bell to a growl and back as it dies. Each stage
// folds what the one before has folded.
type folder struct {
	drive
	hush            hush
	gain            signal.Smooth
	loud            signal.Envelope
	note            touch
	off             offset
	folds           [3]signal.Fold
	swap            swap
	pure, tone, air section
}

func newFolder() Block {
	folder := &folder{hush: newHush(), note: newTouch(0.003, 0.1)}
	folder.loud.Times(0.001, 5)
	folder.loud.Level = 0.05 // as if a note had been played
	return folder
}

func (f *folder) Process(samples, knobs []float32, _ *Context) {
	f.tone.aim(signal.HighShelf, 2500, 0.6, 0.36*knobs[3]-24)
	f.pure.aim(signal.LowPass, 1500, 0.7071, 0)
	f.air.aim(signal.LowPass, 8500, 0.7071, 0)
	f.hush.hear(samples)
	f.part(samples, knobs)
	gain := turned(knobs[0], 3, 24)
	for i, v := range samples {
		note := f.note.next(v)
		if note > 0.0015 { // silence is no note that dies
			f.loud.Next(v)
		}
		loud := f.loud.Level
		samples[i] = v * f.gain.Next(gain) * 0.35 / (loud + 0.03) * float32(math.Sqrt(float64((note+0.001)/(loud+0.001))))
	}
	filtered(samples, &f.pure)
	values := f.up(samples)
	f.off.add(values, 0.015*knobs[1])
	f.folds[0].Process(values)
	f.off.take(values, signal.Sin(f.off.at))
	want := choice(knobs[2], 3)
	for i := range f.swap.turn(want) {
		for j := range values {
			values[j] *= 3.5
		}
		f.folds[i+1].Process(values)
	}
	f.down(samples, values)
	f.hush.fade(samples)
	f.swap.fade(samples, want, [3]float32{-15.5, -18.5, -20}[f.swap.now])
	filtered(samples, &f.tone, &f.air)
	f.join(samples, knobs, -2.3)
}
