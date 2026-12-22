package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "octave-fuzz", Title: "Octave Fuzz", Group: "drive",
		About:  "Fuzz with a ringing octave above",
		New:    newOctafuzz,
		Params: driveParams(percentKnob("fuzz", "Fuzz", 0, 70), percentKnob("octave", "Octave", 0, 100), percentKnob("tone", "Tone", 0, 60))})
}

// octafuzz folds the wave over with a rectifier, which doubles the pitch of a
// note and makes a chord ring like metal, and then clips it. Octave goes from
// the plain fuzz to the wave folded whole.
type octafuzz struct {
	drive
	coupling, smooth, between, dull signal.OnePole
	tone                            section
	gain, gain2                     signal.Smooth
	first, last                     signal.Bend
	fold                            signal.Rectify
}

func newOctafuzz() Block {
	return &octafuzz{coupling: pole(150, 1), smooth: pole(1800, 1), between: pole(150, 4), dull: pole(3000, 4)}
}

func (o *octafuzz) Process(x, p []float32, _ *Context) {
	o.tone.aim(signal.LowPass, turned(p[2], 900, 9000), 0.6, 0)
	o.part(x, p)
	o.coupling.HighPass(x)
	o.smooth.LowPass(x)
	o.gain.Scale(x, 6)
	v := o.up(x)
	o.first.Process(v)
	o.fold.Process(v, p[1]/100)
	o.between.HighPass(v)
	o.dull.LowPass(v)
	o.gain2.Scale(v, turned(p[0], 2, 40))
	o.last.Process(v)
	o.down(x, v)
	filtered(x, &o.tone)
	o.join(x, p, -20)
}
