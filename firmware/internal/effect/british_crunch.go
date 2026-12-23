package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "british-crunch", Title: "British Crunch", Group: "drive",
		About: "A loud British stack through its own speakers, all bark and chest",
		New:   newBritishCrunch,
		Parameters: driveParameters(percentKnob("gain", "Gain", 0, 55), percentKnob("bass", "Bass", 0, 60), percentKnob("middle", "Middle", 0, 80),
			percentKnob("treble", "Treble", 0, 50), percentKnob("presence", "Presence", 0, 50))})
}

// britishCrunch has two transistors in place of tubes and light emitting diodes
// that clip hard, before the tone controls of a British stack, and then what four
// speakers in a closed box make of it: a chest, a bark, and nothing above.
type britishCrunch struct {
	drive
	coupling, between, dull   signal.OnePole
	gain                      signal.Smooth
	first                     uneven
	last                      signal.Clip
	tone                      toneStack
	push, bass, presence, top section
	speaker, paper            section
}

func newBritishCrunch() Block {
	return &britishCrunch{coupling: pole(55, 1), between: pole(90, 4), dull: pole(7000, 4),
		tone: toneStack{parts: &stackParts{250e3, 1e6, 25e3, 33e3, 470e-12, 22e-9, 22e-9}}}
}

func (b *britishCrunch) Process(samples, knobs []float32, _ *Context) {
	b.push.aim(signal.Bell, 800, 0.8, between(knobs[2], -10, 12))
	b.presence.aim(signal.Bell, 2900, 0.9, between(knobs[4], -10, 14))
	b.bass.aim(signal.Bell, 115, 0.9, between(knobs[1], -10, 14))
	b.top.aim(signal.HighShelf, 1800, 0.7071, 0.16*(knobs[3]-50))
	b.speaker.aim(signal.LowPass, 4600, 0.54, 0)
	b.paper.aim(signal.LowPass, 4600, 1.31, 0)
	b.part(samples, knobs)
	b.coupling.HighPass(samples)
	b.gain.Scale(samples, turned(knobs[0], 3, 300))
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
	filtered(samples, &b.push, &b.bass, &b.presence, &b.top, &b.speaker, &b.paper)
	b.join(samples, knobs, -21.7-0.06*(knobs[1]-60)-0.03*(knobs[2]-80)-0.03*(knobs[3]-50)-0.03*(knobs[4]-50))
}
