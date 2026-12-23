package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "ring", Title: "Ring Modulator", Group: "modulation",
		About: "Robots, bells and flying saucers",
		New:   func() Block { return wide(&ring{oscillator: newOscillator(0.4)}) },
		Parameters: []Parameter{
			{Name: "carrier", Title: "Carrier", Unit: "Hz", Min: 10, Max: 4000, Default: 440, Log: true},
			{Name: "fine", Title: "Fine", Unit: "Hz", Min: -50, Max: 50},
			switchKnob("wave", "Wave", 0, "sine", "square"),
			sweepRate(0.05, 20, 0.4),
			sweepSync,
			percentKnob("depth", "Depth", 0, 25),
			toneKnob(6000),
			spreadKnob(10),
			percentKnob("mix", "Mix", 0, 70),
		}})
}

// ring multiplies the sound by a carrier, which moves every partial both up
// and down by its frequency: bells, gongs and robots. An oscillator sweeps the
// carrier by up to two octaves each way, and the right side has one a little
// higher.
type ring struct {
	oscillator oscillator
	knobs      eased
	sides      [2]struct {
		carrier signal.Spin
		low     signal.OnePole
		mix     mixer
		square  slide
	}
}

// works says that a rate needs a depth.
func (*ring) works(knob int, _ bool, knobs func(int) float32) bool {
	return knob != 3 && knob != 4 || knobs(5) > 0
}

func (g *ring) ProcessStereo(left, right, knobs []float32, context *Context) {
	frequency := sweepTarget(knobs[3], knobs[4], context)
	for len(left) > 0 {
		count := min(len(left), span)
		phase, smoothed := g.oscillator.span(frequency, count), g.knobs.span(knobs)
		carrier := max(smoothed[0]+smoothed[1], 1) * signal.Exp2(2*smoothed[5]/100*signal.Sine(phase))
		dry, wet := equal(smoothed[8] / 100)
		// round enough that its harmonics stay below half the rate
		hard := 2 + min(10, 4000/carrier)
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &g.sides[s]
			side.carrier.Tune(carrier * signal.Exp2((float32(s)-0.5)*smoothed[7]/50))
			side.low.Tune(smoothed[6])
			side.mix.to(dry, wet, count)
			side.square.to(smoothed[2], count)
			for i, value := range samples {
				side.carrier.Next()
				w := side.carrier.Sine
				w += side.square.next() * (signal.Tanh(hard*w) - w)
				y, _ := side.low.Process(1.6 * value * w)
				samples[i] = side.mix.next(value, y)
			}
		}
		left, right = left[count:], right[count:]
	}
}
