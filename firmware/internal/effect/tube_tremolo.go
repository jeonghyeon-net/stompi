package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "tube-tremolo", Title: "Tube Tremolo", Group: "modulation",
		About: "Throbs, and growls and sputters at the bottom of each pulse",
		New:   func() Block { return wide(newTubeTremolo()) },
		Parameters: []Parameter{
			sweepRate(0.5, 15, 3.8),
			sweepSync,
			percentKnob("depth", "Depth", 0, 100),
			{Name: "drive", Title: "Push", Unit: "dB", Max: 30, Default: 17},
			percentKnob("lag", "Drag", 0, 80),
			toneKnob(7000),
			percentKnob("sag", "Sag", 0, 30),
		}})
}

// tubeTremolo wiggles the bias of the pair of tubes at the end of a small amp.
// Each half conducts by the square of what is above its cutoff: around the
// middle both do, and are as loud as the bias is high; what is louder than the
// bias gets through with one of them alone. Loud playing charges the capacitors
// before the tubes, which cuts them off even more. So a soft note pulses to
// nothing, and of a loud one only the peaks sputter through at the bottom of
// each pulse. Drag makes the bias fall faster than it recovers; sag lets the supply give way to loud playing.
type tubeTremolo struct {
	oscillator oscillator
	knobs      eased
	level      signal.Envelope
	sides      [2]struct {
		quad     signal.Quad
		four     [4 * span]float32
		bias     slide
		growl    slide
		in, out  slide
		tone     signal.StateVariable
		standing signal.OffsetBlocker
	}
}

func newTubeTremolo() *tubeTremolo {
	tremolo := &tubeTremolo{oscillator: newOscillator(3.8)}
	tremolo.level.Times(0.01, 0.15)
	return tremolo
}

// conduct is what a tube lets through at a voltage above its cutoff: the square,
// round at the corner.
func conduct(voltage float32) float32 {
	open := 0.5 * (voltage + float32(math.Sqrt(float64(voltage*voltage+0.003))))
	return open * open
}

func (t *tubeTremolo) ProcessStereo(left, right, knobs []float32, context *Context) {
	frequency := sweepTarget(knobs[0], knobs[1], context)
	for len(left) > 0 {
		count := min(len(left), span)
		phase, smoothed := t.oscillator.span(frequency, count), t.knobs.span(knobs)
		var loud float32
		for i, v := range left[:count] {
			loud = t.level.Next(louder(v, right[i]))
		}
		depth, drive := smoothed[2]/100, 1.5*signal.Exp2(smoothed[3]/6.0206)
		wave := depth * signal.Sine(0.5*bent(phase, 0.5-0.45*smoothed[4]/100))
		sag := 1 / (1 + 4*smoothed[6]/100*drive*loud)
		bias := 0.5 - wave*(0.675+0.75*drive*sag*loud)
		growl := 0.5 + 12*wave*wave // what gets through is torn off square
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &t.sides[s]
			side.bias.to(bias, 4*count)
			side.growl.to(growl, 4*count)
			side.in.to(drive*sag, 4*count)
			side.out.to(makeup(drive)*(1.1+0.25*depth)/((0.05+0.95*sag)*(1+drive/60)), 4*count)
			side.tone.Tune(smoothed[5], 0.6)
			four := side.four[:4*count]
			side.quad.Up(four, samples)
			for i, v := range four {
				v *= side.in.next()
				at := side.bias.next()
				// both halves together have a gain of 1 at a bias of a half
				four[i] = side.out.next() * signal.Tanh(side.growl.next()*(conduct(at+v)-conduct(at-v)))
			}
			side.quad.Down(samples, four)
			for i, v := range samples {
				v, _, _ = side.tone.Process(side.standing.Process(v))
				samples[i] = v
			}
		}
		left, right = left[count:], right[count:]
	}
}
