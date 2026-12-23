package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "octave-fuzz", Title: "Octave Fuzz", Group: "drive",
		About:      "The note itself is gone: a ringing fuzz an octave above it",
		New:        newOctaveFuzz,
		Parameters: driveParameters(percentKnob("fuzz", "Fuzz", 0, 55), percentKnob("octave", "Octave", 0, 100), percentKnob("tone", "Tone", 0, 70))})
}

// octaveFuzz takes all but the lowest note away and folds it over with a rectifier,
// which doubles its pitch, takes out what is left of the note, and then clips that,
// which gives the edge back. Octave goes from the plain fuzz to the wave folded whole.
type octaveFuzz struct {
	drive
	coupling, dull signal.OnePole
	lowest         lowest
	tone, edge     section
	gain, gain2    signal.Smooth
	first, last    signal.Bend
	between        signal.OnePole
	fold           signal.Rectify
}

func newOctaveFuzz() Block {
	return &octaveFuzz{coupling: pole(60, 1), lowest: newLowest(), dull: pole(8000, 4)}
}

func (o *octaveFuzz) Process(samples, knobs []float32, _ *Context) {
	o.tone.aim(signal.LowPass, turned(knobs[2], 600, 9000), 0.7071, 0)
	o.edge.aim(signal.HighShelf, 1800, 0.7071, 10)
	o.part(samples, knobs)
	o.coupling.HighPass(samples)
	o.lowest.process(samples)
	o.gain.Scale(samples, 6)
	values := o.up(samples)
	o.first.Process(values)
	o.fold.Process(values, 0.35+0.0065*knobs[1])
	o.between.Tune(0.6 * o.lowest.hertz) // of four times the rate
	o.between.HighPass(values)
	o.dull.LowPass(values)
	o.gain2.Scale(values, turned(knobs[0], 6, 120))
	o.last.Process(values)
	o.down(samples, values)
	filtered(samples, &o.tone, &o.edge)
	o.join(samples, knobs, -20.8)
}
