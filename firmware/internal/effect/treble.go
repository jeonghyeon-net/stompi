package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "treble", Title: "Treble Booster", Group: "drive",
		About: "Pushes the top into the amp, sweet and sharp",
		New:   func() Block { return &treble{} },
		Parameters: []Parameter{percentKnob("boost", "Boost", 0, 55), switchKnob("range", "Range", 0, "treble", "middle", "full"),
			percentKnob("bias", "Bias", 0, 50), levelParameter}})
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

func (t *treble) Process(samples, knobs []float32, _ *Context) {
	voice := [3][4]float32{{900, -24, 8000, -14}, {300, -24, 1900, -18}, {90, -6, 6000, -20.5}}[choice(knobs[1], 3)]
	t.cap.aim(signal.LowShelf, voice[0], 0.5, voice[1])
	t.body.aim(signal.LowPass, voice[2], 0.7071, 0)
	filtered(samples, &t.cap, &t.body)
	t.boost.Scale(samples, turned(knobs[0], 16, 500))
	values := t.up(samples)
	bias := 0.02 * knobs[2]
	t.bend.process(values, bias)
	t.down(samples, values)
	t.out(samples, knobs[3]+voice[3]-7.8+0.08*(55-knobs[0])+5*signal.Log2(1+bias*bias))
}
