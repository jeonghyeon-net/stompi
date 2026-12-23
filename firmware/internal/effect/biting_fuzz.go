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
// middles that a pair of transistors does not have.
type bitingFuzz struct {
	drive
	coupling, between, dull signal.OnePole
	snarl, tone             section
	gain                    signal.Smooth
	first, last             uneven
}

func newBitingFuzz() Block {
	return &bitingFuzz{coupling: pole(120, 1), between: pole(300, 4), dull: pole(4500, 4)}
}

func (b *bitingFuzz) Process(samples, knobs []float32, _ *Context) {
	b.snarl.aim(signal.Bell, 1700, 1.6, between(knobs[2], -8, 26))
	b.tone.aim(signal.LowPass, turned(knobs[3], 900, 10000), 0.7071, 0)
	b.part(samples, knobs)
	b.coupling.HighPass(samples)
	b.gain.Scale(samples, turned(knobs[0], 17, 90))
	values := b.up(samples)
	b.first.process(values, 0.7)
	b.between.HighPass(values)
	b.dull.LowPass(values)
	for i := range values {
		values[i] *= 9
	}
	b.last.process(values, -0.05*knobs[1])
	b.down(samples, values)
	filtered(samples, &b.snarl, &b.tone)
	b.join(samples, knobs, -23.7-0.05*(knobs[2]-38)-0.04*(knobs[0]-62))
}
