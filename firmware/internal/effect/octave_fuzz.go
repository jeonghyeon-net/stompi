package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "octave-fuzz", Title: "Octave Fuzz", Group: "drive",
		About:      "Fuzz with a ringing octave above",
		New:        newOctaveFuzz,
		Parameters: driveParameters(percentKnob("fuzz", "Fuzz", 0, 55), percentKnob("octave", "Octave", 0, 100), percentKnob("tone", "Tone", 0, 60))})
}

// octaveFuzz folds the wave over with a rectifier, which doubles the pitch of a
// note and makes a chord ring like metal, and then clips it. Octave goes from
// the plain fuzz to the wave folded whole.
type octaveFuzz struct {
	drive
	coupling, smooth, between, dull signal.OnePole
	tone                            section
	gain, gain2                     signal.Smooth
	first, last                     signal.Bend
	fold                            signal.Rectify
}

func newOctaveFuzz() Block {
	return &octaveFuzz{coupling: pole(80, 1), smooth: pole(1800, 1), between: pole(150, 4), dull: pole(3000, 4)}
}

func (o *octaveFuzz) Process(samples, knobs []float32, _ *Context) {
	o.tone.aim(signal.LowPass, turned(knobs[2], 900, 9000), 0.6, 0)
	o.part(samples, knobs)
	o.coupling.HighPass(samples)
	o.smooth.LowPass(samples)
	o.gain.Scale(samples, 6)
	values := o.up(samples)
	o.first.Process(values)
	o.fold.Process(values, knobs[1]/100)
	o.between.HighPass(values)
	o.dull.LowPass(values)
	o.gain2.Scale(values, turned(knobs[0], 3, 40))
	o.last.Process(values)
	o.down(samples, values)
	filtered(samples, &o.tone)
	o.join(samples, knobs, -21.5)
}
