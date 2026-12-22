package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "doom-fuzz", Title: "Doom Fuzz", Group: "drive",
		About: "A torn wall of octaves with a hole in the middles",
		New:   newDoomFuzz,
		Parameters: driveParameters(percentKnob("expand", "Expand", 0, 60), percentKnob("octave", "Octave", 0, 85),
			switchKnob("voice", "Voice", 0, "scooped", "full"), percentKnob("tone", "Tone", 0, 60))})
}

// doomFuzz splits the wave into two that mirror each other and adds what each
// leaves above its middle, which folds it into the octave above; the two never
// match, so the note stays beneath. Only a round note folds into its octave, so the
// highs of the strings stay out of it, as with a pickup at the neck and its tone
// turned down. A pair of diodes squares that, and a notch at 1 kHz takes the middles out.
type doomFuzz struct {
	drive
	coupling, between, dull   signal.OnePole
	neck, notch, weight, tone section
	gain                      signal.Smooth
	first                     signal.Bend
	fold                      signal.Rectify
	last                      signal.Clip
	swap                      swap
}

func newDoomFuzz() Block {
	return &doomFuzz{coupling: pole(30, 1), between: pole(150, 4), dull: pole(8000, 4)}
}

func (d *doomFuzz) Process(samples, knobs []float32, _ *Context) {
	want := choice(knobs[2], 2)
	voice := [2][3]float32{{-20, 2, 3}, {4, 0, 0}}[d.swap.turn(want)]
	d.neck.aim(signal.LowPass, 160, 0.6, 0)
	d.notch.aim(signal.Bell, 1000, 1.8, voice[0])
	d.weight.aim(signal.LowShelf, 150, 0.7071, voice[1])
	d.tone.aim(signal.LowPass, turned(knobs[3], 1200, 10000), 0.7071, 0)
	d.part(samples, knobs)
	d.coupling.HighPass(samples)
	filtered(samples, &d.neck)
	d.gain.Scale(samples, turned(knobs[0], 1.5, 25))
	values := d.up(samples)
	d.first.Process(values)
	d.fold.Process(values, 0.3+0.007*knobs[1])
	d.between.HighPass(values)
	d.dull.LowPass(values)
	for i := range values {
		values[i] *= 120
	}
	d.last.Process(values)
	d.down(samples, values)
	d.swap.fade(samples, want, voice[2])
	filtered(samples, &d.notch, &d.weight, &d.tone)
	d.join(samples, knobs, -27)
}
