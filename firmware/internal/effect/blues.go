package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "blues", Title: "Blues Breakup", Group: "drive",
		About: "Clean when you pick softly, breaks up when you dig in",
		New:   newBlues,
		Parameters: driveParameters(percentKnob("gain", "Gain", 0, 45), percentKnob("touch", "Touch", 0, 60),
			Parameter{Name: "body", Title: "Body", Unit: "dB", Min: -12, Max: 12, Default: 4}, percentKnob("tone", "Tone", 0, 60))})
}

// blues is a small amp about to break up, in two uneven stages of little
// gain. Touch lets the playing turn the gain: soft picking stays clean and
// bright, and digging in growls.
type blues struct {
	drive
	between, dull     signal.OnePole
	body, scoop, tone section
	envelope          touch
	gain, touch       signal.Smooth
	first, last       uneven
}

func newBlues() Block {
	return &blues{between: pole(60, 4), dull: pole(9000, 4), envelope: newTouch(0.002, 0.12)}
}

func (b *blues) Process(samples, knobs []float32, _ *Context) {
	b.body.aim(signal.LowShelf, 250, 0.7071, knobs[2])
	b.tone.aim(signal.HighShelf, 1600, 0.6, (knobs[3]-50)*0.36)
	b.scoop.aim(signal.Bell, 550, 0.6, -9)
	b.part(samples, knobs)
	gain := turned(knobs[0], 1.5, 30)
	for i, v := range samples {
		e, touch := b.envelope.next(v), b.touch.Next(knobs[1]/100)
		samples[i] = v * b.gain.Next(gain) * (1 - touch + touch*9*e/(e+0.25))
	}
	values := b.up(samples)
	b.first.process(values, 0.6)
	b.between.HighPass(values)
	b.dull.LowPass(values)
	for i := range values {
		values[i] *= -2
	}
	b.last.process(values, 0.4)
	b.down(samples, values)
	filtered(samples, &b.body, &b.scoop, &b.tone)
	b.join(samples, knobs, -18)
}
