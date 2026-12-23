package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "blues", Title: "Blues Breakup", Group: "drive",
		About: "A small wooden amp: chimes when you pick softly, barks when you dig in",
		New:   newBlues,
		Parameters: driveParameters(percentKnob("gain", "Gain", 0, 70), percentKnob("touch", "Touch", 0, 80),
			Parameter{Name: "body", Title: "Body", Unit: "dB", Min: -12, Max: 12, Default: 5}, percentKnob("tone", "Tone", 0, 75))})
}

// blues is a small amp about to break up, in two uneven stages of little
// gain. Touch lets the playing turn the gain: soft picking stays clean and
// bright, and digging in growls and jumps out. Its box rings low in the
// middles, and there is a hole above that, which fills with a bark when it is hit hard.
type blues struct {
	drive
	between, dull, chime        signal.OnePole
	body, box, scoop, tone, top section
	envelope                    touch
	gain, touch                 signal.Smooth
	first, last                 uneven
	lift                        [MaxFrames]float32
	hard                        float32 // how hard it is played, from 0 to 1
}

func newBlues() Block {
	return &blues{between: pole(60, 4), dull: pole(9000, 4), chime: pole(2500, 1), envelope: newTouch(0.002, 0.12)}
}

func (b *blues) Process(samples, knobs []float32, _ *Context) {
	b.body.aim(signal.LowShelf, 300, 0.7071, knobs[2])
	b.tone.aim(signal.HighShelf, 1600, 0.6, (knobs[3]-50)*0.36)
	b.box.aim(signal.Bell, 300, 1.2, 14)
	b.scoop.aim(signal.Bell, 800, 0.6, 14*(b.hard-1))
	b.top.aim(signal.LowPass, 8500, 0.7071, 0)
	b.part(samples, knobs)
	gain := turned(knobs[0], 1.2, 50)
	for i, v := range samples {
		e, touch := b.envelope.next(v), b.touch.Next(knobs[1]/100)
		soft := 0.0036 / (e*e + 0.0036)
		b.hard = e * e / (e*e + 0.015)
		_, chime := b.chime.Process(v)
		pushed := 1 + touch*(8*(1-soft)-0.9)
		samples[i] = (v + 22*touch*soft*chime) * b.gain.Next(gain) * pushed
		b.lift[i] = 1 - 0.9*touch*soft
	}
	values := b.up(samples)
	b.first.process(values, 0.6)
	b.between.HighPass(values)
	b.dull.LowPass(values)
	for i := range values {
		values[i] *= 2
	}
	b.last.process(values, 0.4)
	b.down(samples, values)
	for i := range samples {
		samples[i] *= b.lift[i]
	}
	filtered(samples, &b.body, &b.box, &b.scoop, &b.tone, &b.top)
	b.join(samples, knobs, -26)
}
