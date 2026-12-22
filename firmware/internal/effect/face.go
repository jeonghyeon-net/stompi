package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "face", Title: "Round Fuzz", Group: "drive",
		About: "Round, woolly fuzz that cleans up with your volume",
		New:   newFace,
		Params: driveParams(percentKnob("fuzz", "Fuzz", 0, 75), Param{Name: "input", Title: "Input", Unit: "dB", Min: -30, Max: 6},
			percentKnob("bias", "Bias", 0, 65), percentKnob("tone", "Tone", 0, 35))})
}

// face is two transistors in a loop. Its input draws on the guitar, so that
// the gain falls with the guitar's volume, or the input knob, and it cleans up
// to a bright chime; and the playing pushes the bias, which starves the end of
// a note when it is low already.
type face struct {
	drive
	coupling, between, dull signal.OnePole
	tone, round             section
	env                     touch
	input, gain, off        signal.Smooth
	first, last             uneven
}

func newFace() Block {
	return &face{coupling: pole(50, 1), between: pole(30, 4), dull: pole(5000, 4), env: newTouch(0.002, 0.1)}
}

func (f *face) Process(x, p []float32, _ *Context) {
	f.tone.aim(signal.LowPass, turned(p[3], 700, 9000), 0.6, 0)
	f.round.aim(signal.Bell, 160, 0.7, 7)
	f.part(x, p)
	f.coupling.HighPass(x)
	input, gain, off := signal.Gain(p[1]), turned(p[0], 2, 120), 0.015*(100-p[2])
	for i, v := range x {
		v *= f.input.Next(input)
		e := f.env.next(v)
		g := f.gain.Next(gain) * e / (e + 0.05)
		x[i] = g*v - f.off.Next(off)*min(g*e, 2)
	}
	v := f.up(x)
	f.first.process(v, -off)
	f.between.HighPass(v)
	f.dull.LowPass(v)
	for i := range v {
		v[i] *= 3
	}
	f.last.process(v, 0.5)
	f.down(x, v)
	filtered(x, &f.tone, &f.round)
	f.join(x, p, -18)
}
