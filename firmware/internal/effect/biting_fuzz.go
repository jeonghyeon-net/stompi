package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "biting-fuzz", Title: "Biting Fuzz", Group: "drive",
		About: "A fuzz with a snarl like a half open wah, it cuts through any band",
		New:   newBitingFuzz,
		Parameters: driveParameters(percentKnob("attack", "Attack", 0, 62), percentKnob("bias", "Bias", 0, 50), percentKnob("middles", "Middles", 0, 70),
			percentKnob("tone", "Tone", 0, 70))})
}

// bitingFuzz is three germanium transistors in a row, the last two in a loop: more
// gain than any fuzz before it, uneven at every step, and so a snarl in the
// middles that a pair of transistors does not have. The bias of the last gives way with
// the loudness, so that a soft note is not chopped.
type bitingFuzz struct {
	drive
	hush                    hush
	coupling, between, dull signal.OnePole
	snarl, body, tone       section
	gain                    signal.Smooth
	loud                    touch
	first, last             uneven
}

func newBitingFuzz() Block {
	return &bitingFuzz{hush: newHush(), coupling: pole(115, 1), between: pole(250, 4), dull: pole(4500, 4), loud: newTouch(0.003, 0.15)}
}

func (b *bitingFuzz) Process(samples, knobs []float32, _ *Context) {
	b.snarl.aim(signal.Bell, 1700, 1.6, between(knobs[2], -8, 26))
	b.body.aim(signal.Bell, 170, 0.7, 4)
	b.tone.aim(signal.LowPass, turned(knobs[3], 900, 10000), 0.7071, 0)
	b.hush.hear(samples)
	b.part(samples, knobs)
	b.coupling.HighPass(samples)
	loud := float32(0)
	for _, v := range samples {
		loud = b.loud.next(v)
	}
	b.gain.Scale(samples, turned(knobs[0], 17, 90))
	values := b.up(samples)
	b.first.process(values, 0.7)
	b.between.HighPass(values)
	b.dull.LowPass(values)
	for i := range values {
		values[i] *= 9
	}
	b.last.process(values, -0.05*knobs[1]*min(0.3+loud/0.03, 1))
	b.down(samples, values)
	b.hush.fade(samples)
	filtered(samples, &b.snarl, &b.body, &b.tone)
	b.join(samples, knobs, -24-0.05*(knobs[2]-38)-0.04*(knobs[0]-62))
}
