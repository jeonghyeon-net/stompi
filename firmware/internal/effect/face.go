package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "face", Title: "Round Fuzz", Group: "drive",
		About: "Round, woolly fuzz that cleans up with your volume",
		New:   newFace,
		Parameters: driveParameters(percentKnob("fuzz", "Fuzz", 0, 90), Parameter{Name: "input", Title: "Input", Unit: "dB", Min: -30, Max: 6},
			percentKnob("bias", "Bias", 0, 60), percentKnob("tone", "Tone", 0, 38))})
}

// face is two transistors in a loop. Its input draws on the guitar, so that
// the gain falls with the guitar's volume, or the input knob, and it cleans up
// to a bright chime; and the playing pushes the bias, which starves the end of
// a note when it is low already.
type face struct {
	drive
	coupling, between, dull signal.OnePole
	tone, round             section
	envelope                touch
	input, gain, off        signal.Smooth
	lift                    [MaxFrames]float32
	first, last             uneven
}

func newFace() Block {
	return &face{input: signal.Smooth{Value: 1}, coupling: pole(30, 1), between: pole(30, 4), dull: pole(9000, 4), envelope: newTouch(0.002, 0.1)}
}

func (f *face) Process(samples, knobs []float32, _ *Context) {
	f.tone.aim(signal.LowPass, turned(knobs[3], 500, 9000), 0.6, 0)
	f.round.aim(signal.LowShelf, 220, 0.7071, 9)
	f.part(samples, knobs)
	f.coupling.HighPass(samples)
	input, gain, off := signal.Gain(knobs[1]), turned(knobs[0], 8, 120), 0.015*(100-knobs[2])
	for i, v := range samples {
		loud := f.input.Next(input)
		f.lift[i] = 1 / float32(math.Sqrt(float64(loud)))
		v *= loud
		e := f.envelope.next(v)
		g := f.gain.Next(gain) * e / (e + 0.02)
		samples[i] = g*v - f.off.Next(off)*min(g*e, 2)
	}
	values := f.up(samples)
	f.first.process(values, -off)
	f.between.HighPass(values)
	f.dull.LowPass(values)
	for i := range values {
		values[i] *= 3
	}
	f.last.process(values, 0.5)
	f.down(samples, values)
	filtered(samples, &f.tone, &f.round)
	for i := range samples {
		samples[i] *= f.lift[i]
	}
	f.join(samples, knobs, -25.2)
}
