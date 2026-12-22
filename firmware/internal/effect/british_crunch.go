package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "british-crunch", Title: "British Crunch", Group: "drive",
		About: "A loud British stack in a box, all bark and bite",
		New:   newBritishCrunch,
		Parameters: driveParameters(percentKnob("gain", "Gain", 0, 65), percentKnob("bass", "Bass", 0, 53), percentKnob("middle", "Middle", 0, 88),
			percentKnob("treble", "Treble", 0, 35), percentKnob("presence", "Presence", 0, 49))})
}

// britishCrunch has two transistors in place of tubes and light emitting diodes
// that clip hard, before the tone controls of a British stack.
type britishCrunch struct {
	drive
	coupling, between, dull   signal.OnePole
	gain                      signal.Smooth
	first                     uneven
	last                      signal.Clip
	tone                      toneStack
	push, bass, presence, air section
}

func newBritishCrunch() Block {
	return &britishCrunch{coupling: pole(55, 1), between: pole(90, 4), dull: pole(7000, 4),
		tone: toneStack{parts: &stackParts{250e3, 1e6, 25e3, 33e3, 470e-12, 22e-9, 22e-9}}}
}

func (b *britishCrunch) Process(samples, knobs []float32, _ *Context) {
	b.push.aim(signal.Bell, 1050, 0.7, 6)
	b.presence.aim(signal.HighShelf, 3000, 0.7071, between(knobs[4], -8, 12))
	b.bass.aim(signal.LowShelf, 200, 0.7071, 0.17*(knobs[1]-50))
	b.air.aim(signal.LowPass, 8000, 0.7071, 0)
	b.part(samples, knobs)
	b.coupling.HighPass(samples)
	b.gain.Scale(samples, turned(knobs[0], 5, 300))
	values := b.up(samples)
	b.first.process(values, 0.6)
	b.between.HighPass(values)
	b.dull.LowPass(values)
	for i := range values {
		values[i] *= 4
	}
	b.last.Process(values)
	b.tone.run(values, [3]float32{knobs[3] / 100, knobs[2] / 100, signal.Exp2(5 * (knobs[1]/100 - 1))})
	b.down(samples, values)
	filtered(samples, &b.push, &b.bass, &b.presence, &b.air)
	b.join(samples, knobs, -24)
}
