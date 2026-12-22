package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "treble", Title: "Treble Booster", Group: "drive",
		About: "Pushes the top into the amp, sweet and sharp",
		New:   func() Block { return &treble{} },
		Params: []Param{percentKnob("boost", "Boost", 0, 55), switchKnob("range", "Range", 0, "treble", "middle", "full"),
			percentKnob("bias", "Bias", 0, 50), levelParam}})
}

// treble is one germanium transistor behind a small capacitor, which made
// dark amps sing: little is left of the lows, and what is loud bends far more
// on one side than on the other. The range chooses the capacitor.
type treble struct {
	clipping
	cap, body section
	boost     signal.Smooth
	bend      uneven
}

func (t *treble) Process(x, p []float32, _ *Context) {
	r := [3][2]float32{{2400, -8}, {800, -12}, {100, -14}}[choice(p[1], 3)]
	t.cap.aim(signal.HighPass, r[0], 0.5, 0)
	t.body.aim(signal.LowPass, 7000, 0.7071, 0)
	filtered(x, &t.cap, &t.body)
	t.boost.Scale(x, turned(p[0], 2, 60))
	v := t.up(x)
	t.bend.process(v, 0.02*p[2])
	t.down(x, v)
	t.out(x, p[3]+r[1])
}
