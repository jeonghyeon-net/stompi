package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "fuzz", Title: "Sustain Fuzz", Group: "drive",
		About:      "An endless wall of lows and sizzle with a canyon between them",
		New:        newFuzz,
		Parameters: driveParameters(percentKnob("fuzz", "Sustain", 0, 60), percentKnob("tone", "Tone", 0, 50), percentKnob("middles", "Middles", 0, 10))})
}

// fuzz is the wall of sound of four transistors, after the model in Yeh's
// thesis: two soft clippers in a row with filters between them, whose gain
// holds a note for ever, and a tone that scoops the middles between a low pass
// and a high pass. Middles fills the scoop, for a band that would drown it.
type fuzz struct {
	drive
	hush                                  hush
	coupling, between, round, lows, highs signal.OnePole
	gain, gain2, tone, middles            signal.Smooth
	first, last                           signal.Bend
	canyon, top                           section
}

func newFuzz() Block {
	return &fuzz{hush: newHush(), coupling: pole(60, 1), between: pole(80, 4), round: pole(3500, 4), lows: pole(230, 1), highs: pole(2300, 1)}
}

func (f *fuzz) Process(samples, knobs []float32, _ *Context) {
	f.canyon.aim(signal.Bell, 850, 0.7, between(knobs[2], -16, 8))
	f.top.aim(signal.LowPass, 6500, 0.7071, 0)
	f.hush.hear(samples)
	f.part(samples, knobs)
	f.coupling.HighPass(samples)
	gain := turned(knobs[0], 4, 80)
	f.gain.Scale(samples, gain)
	values := f.up(samples)
	f.first.Process(values)
	f.between.HighPass(values)
	f.round.LowPass(values)
	f.gain2.Scale(values, gain)
	f.last.Process(values)
	f.down(samples, values)
	f.hush.fade(samples)
	for i, y := range samples {
		m, middles := f.tone.Next(knobs[1]/100), f.middles.Next(knobs[2]/100)
		l, _ := f.lows.Process(y)
		_, h := f.highs.Process(y)
		samples[i] = 1.5*((1-m)*l+m*h) + middles*(y-l-h)
	}
	filtered(samples, &f.canyon, &f.top)
	f.join(samples, knobs, -15.2-0.1*(knobs[2]-10)+0.1*min(knobs[1]-50, 0)+0.15*min(max(knobs[1]-50, 0), 25))
}
