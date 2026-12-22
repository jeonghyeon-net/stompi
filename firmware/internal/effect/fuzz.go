package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "fuzz", Title: "Sustain Fuzz", Group: "drive",
		About:  "Endless singing sustain with a scoop in the middles",
		New:    newFuzz,
		Params: driveParams(percentKnob("fuzz", "Sustain", 0, 70), percentKnob("tone", "Tone", 0, 50), percentKnob("middles", "Middles", 0, 15))})
}

// fuzz is the wall of sound of four transistors, after the model in Yeh's
// thesis: two soft clippers in a row with filters between them, whose gain
// holds a note for ever, and a tone that scoops the mids between a low pass
// and a high pass. Mids fills the scoop, for a band that would drown it.
type fuzz struct {
	drive
	coupling, between, round, lows, highs signal.OnePole
	gain, gain2, tone, mids               signal.Smooth
	first, last                           signal.Bend
}

func newFuzz() Block {
	return &fuzz{coupling: pole(60, 1), between: pole(80, 4), round: pole(3500, 4), lows: pole(230, 1), highs: pole(2300, 1)}
}

func (f *fuzz) Process(x, p []float32, _ *Context) {
	f.part(x, p)
	f.coupling.HighPass(x)
	gain := turned(p[0], 2, 64)
	f.gain.Scale(x, gain)
	v := f.up(x)
	f.first.Process(v)
	f.between.HighPass(v)
	f.round.LowPass(v)
	f.gain2.Scale(v, gain)
	f.last.Process(v)
	f.down(x, v)
	for i, y := range x {
		m, mids := f.tone.Next(p[1]/100), f.mids.Next(p[2]/100)
		l, _ := f.lows.Process(y)
		_, h := f.highs.Process(y)
		x[i] = 1.5*((1-m)*l+m*h) + mids*(y-l-h)
	}
	f.join(x, p, -19)
}
