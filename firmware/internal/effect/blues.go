package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "blues", Title: "Blues Breakup", Group: "drive",
		About: "Clean when you pick softly, breaks up when you dig in",
		New:   newBlues,
		Params: driveParams(percentKnob("gain", "Gain", 0, 45), percentKnob("touch", "Touch", 0, 60),
			Param{Name: "body", Title: "Body", Unit: "dB", Min: -12, Max: 12, Default: 4}, percentKnob("tone", "Tone", 0, 60))})
}

// blues is a small amp about to break up, in two uneven stages of little
// gain. Touch lets the playing turn the gain: soft picking stays clean and
// bright, and digging in growls.
type blues struct {
	drive
	between, dull     signal.OnePole
	body, scoop, tone section
	env               touch
	gain, touch       signal.Smooth
	first, last       uneven
}

func newBlues() Block {
	return &blues{between: pole(60, 4), dull: pole(9000, 4), env: newTouch(0.002, 0.12)}
}

func (b *blues) Process(x, p []float32, _ *Context) {
	b.body.aim(signal.LowShelf, 250, 0.7071, p[2])
	b.tone.aim(signal.HighShelf, 1600, 0.6, (p[3]-50)*0.36)
	b.scoop.aim(signal.Bell, 550, 0.6, -9)
	b.part(x, p)
	gain := turned(p[0], 1.5, 30)
	for i, v := range x {
		e, touch := b.env.next(v), b.touch.Next(p[1]/100)
		x[i] = v * b.gain.Next(gain) * (1 - touch + touch*9*e/(e+0.25))
	}
	v := b.up(x)
	b.first.process(v, 0.6)
	b.between.HighPass(v)
	b.dull.LowPass(v)
	for i := range v {
		v[i] *= -2
	}
	b.last.process(v, 0.4)
	b.down(x, v)
	filtered(x, &b.body, &b.scoop, &b.tone)
	b.join(x, p, -18)
}
