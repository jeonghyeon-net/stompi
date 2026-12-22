package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "fuzz", Title: "Sustain Fuzz", Group: "drive",
		About:      "Endless singing sustain with a scoop in the middles",
		New:        newFuzz,
		Parameters: driveParameters(percentKnob("fuzz", "Sustain", 0, 40), percentKnob("tone", "Tone", 0, 50), percentKnob("middles", "Middles", 0, 15))})
}

// fuzz is the wall of sound of four transistors, after the model in Yeh's
// thesis: two soft clippers in a row with filters between them, whose gain
// holds a note for ever, and a tone that scoops the middles between a low pass
// and a high pass. Middles fills the scoop, for a band that would drown it.
type fuzz struct {
	drive
	coupling, between, round, lows, highs signal.OnePole
	gain, gain2, tone, middles            signal.Smooth
	first, last                           signal.Bend
	top                                   section
}

func newFuzz() Block {
	return &fuzz{coupling: pole(60, 1), between: pole(80, 4), round: pole(3500, 4), lows: pole(230, 1), highs: pole(2300, 1)}
}

func (f *fuzz) Process(samples, knobs []float32, _ *Context) {
	f.top.aim(signal.LowPass, 3500, 0.6, 0)
	f.part(samples, knobs)
	f.coupling.HighPass(samples)
	gain := turned(knobs[0], 5, 64)
	f.gain.Scale(samples, gain)
	values := f.up(samples)
	f.first.Process(values)
	f.between.HighPass(values)
	f.round.LowPass(values)
	f.gain2.Scale(values, gain)
	f.last.Process(values)
	f.down(samples, values)
	for i, y := range samples {
		m, middles := f.tone.Next(knobs[1]/100), f.middles.Next(knobs[2]/100)
		l, _ := f.lows.Process(y)
		_, h := f.highs.Process(y)
		samples[i] = 1.5*((1-m)*l+m*h) + middles*(y-l-h)
	}
	filtered(samples, &f.top)
	f.join(samples, knobs, -19)
}
