package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "doom-fuzz", Title: "Doom Fuzz", Group: "drive",
		About: "A torn wall of octaves with a hole in the middles",
		New:   newDoomFuzz,
		Parameters: driveParameters(percentKnob("expand", "Expand", 0, 60), percentKnob("octave", "Octave", 0, 80),
			switchKnob("voice", "Voice", 0, "scooped", "full"), percentKnob("tone", "Tone", 0, 60))})
}

// doomFuzz splits the wave into two that mirror each other and adds what each
// leaves above its middle, which folds it into the octave above; the two never
// match, so the note stays beneath. A pair of germanium diodes squares that, and a
// notch at 1 kHz takes the middles out.
type doomFuzz struct {
	drive
	coupling, round, between, dull signal.OnePole
	notch, weight, tone            section
	gain                           signal.Smooth
	first                          signal.Bend
	fold                           signal.Rectify
	last                           signal.Clip
	swap                           swap
}

func newDoomFuzz() Block {
	return &doomFuzz{coupling: pole(30, 1), round: pole(2600, 4), between: pole(25, 4), dull: pole(3500, 4)}
}

func (d *doomFuzz) Process(samples, knobs []float32, _ *Context) {
	want := choice(knobs[2], 2)
	voice := [2][3]float32{{-22, 5, 3}, {4, 0, 0}}[d.swap.turn(want)]
	d.notch.aim(signal.Bell, 1000, 1, voice[0])
	d.weight.aim(signal.LowShelf, 150, 0.7071, voice[1])
	d.tone.aim(signal.LowPass, turned(knobs[3], 1200, 10000), 0.7071, 0)
	d.part(samples, knobs)
	d.coupling.HighPass(samples)
	d.gain.Scale(samples, turned(knobs[0], 5, 80))
	values := d.up(samples)
	d.first.Process(values)
	d.round.LowPass(values)
	d.fold.Process(values, knobs[1]/100)
	d.between.HighPass(values)
	d.dull.LowPass(values)
	for i := range values {
		values[i] *= 10
	}
	d.last.Process(values)
	d.down(samples, values)
	d.swap.fade(samples, want, voice[2])
	filtered(samples, &d.notch, &d.weight, &d.tone)
	d.join(samples, knobs, -27)
}
