package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "ring", Title: "Ring Modulator", Group: "modulation",
		About: "Bells, robots and broken radios",
		New:   func() Block { return wide(&ring{lfo: newLFO(0.5)}) },
		Params: []Param{
			{Name: "carrier", Title: "Carrier", Unit: "Hz", Min: 10, Max: 4000, Default: 330, Log: true},
			{Name: "fine", Title: "Fine", Unit: "Hz", Min: -50, Max: 50},
			switchKnob("wave", "Wave", 0, "sine", "square"),
			sweepRate(0.05, 20, 0.5),
			sweepSync,
			percentKnob("depth", "Depth", 0, 15),
			toneKnob(6000),
			spreadKnob(10),
			percentKnob("mix", "Mix", 0, 75),
		}})
}

// ring multiplies the sound by a carrier, which moves every partial both up
// and down by its frequency: bells, gongs and robots. An LFO sweeps the
// carrier by up to two octaves each way, and the right side has one a little
// higher.
type ring struct {
	lfo   lfo
	knobs eased
	sides [2]struct {
		carrier signal.Spin
		low     signal.OnePole
		mix     mixer
		square  slide
	}
}

func (g *ring) ProcessStereo(l, r, p []float32, c *Context) {
	hz := sweepTarget(p[3], p[4], c)
	for len(l) > 0 {
		n := min(len(l), span)
		phase, k := g.lfo.span(hz, n), g.knobs.span(p)
		carrier := max(k[0]+k[1], 1) * signal.Exp2(2*k[5]/100*signal.Sine(phase))
		dry, wet := equal(k[8] / 100)
		// round enough that its harmonics stay below half the rate
		hard := 2 + min(10, 4000/carrier)
		for s, x := range [2][]float32{l[:n], r[:n]} {
			side := &g.sides[s]
			side.carrier.Tune(carrier * (1 + float32(s)*k[7]/200))
			side.low.Tune(k[6])
			side.mix.to(dry, wet, n)
			side.square.to(k[2], n)
			for i, v := range x {
				side.carrier.Next()
				w := side.carrier.Sin
				w += side.square.next() * (signal.Tanh(hard*w) - w)
				y, _ := side.low.Process(1.7 * v * w)
				x[i] = side.mix.next(v, y)
			}
		}
		l, r = l[n:], r[n:]
	}
}
