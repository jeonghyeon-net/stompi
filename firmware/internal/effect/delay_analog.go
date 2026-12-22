package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	parameters := echoKnobs(330, 60, 60, cutKnobs(60, 3000,
		Parameter{Name: "drive", Title: "Drive", Unit: "dB", Max: 30, Default: 10},
		sweepRate(0.1, 8, 0.8),
		percentKnob("depth", "Depth", 0, 60),
	)...)
	parameters[2].Max = 120 // past 100 it sings on its own
	parameters[5].Min, parameters[5].Max = 800, 8000
	register(&Kind{Name: "analog", Title: "Analog Delay", Group: "delay",
		About: "Dark, warm repeats that melt together",
		New:   newAnalog, Parameters: parameters})
}

// analog is a bucket brigade: a compander squeezes the sound into a chain of
// capacitors and lets it out again. The longer the time, the slower its clock,
// and the darker the filters that keep the clock out.
type analog struct {
	echo
	cuts
	line         *signal.Delay
	reel         reel
	steep        [2]signal.StateVariable
	press, let   signal.Envelope
	oscillator   oscillator
	depth, bend  signal.Smooth
	preamplifier preamplifier
	still        signal.OffsetBlocker
}

func newAnalog() Block {
	analog := &analog{line: newLine(1), oscillator: newOscillator(0.8), preamplifier: newPreamplifier(0)}
	analog.press.Times(0.004, 0.06)
	analog.let.Times(0.004, 0.06)
	return analog
}

func (a *analog) Process(samples, knobs []float32, context *Context) {
	if a.asleep(samples, samples, knobs, context) {
		return
	}
	a.reel.next(a.time)
	clock := min(max(float32(math.Sqrt(float64(0.33*Rate/a.reel.at))), 0.35), 3)
	a.tune(knobs[4], min(knobs[5]*clock, 12000))
	top := 1.3 * a.most.frequency
	a.steep[1].Tune(top, 0.6)
	driven, depth := a.preamplifier.drive(samples, signal.Gain(knobs[6])), knobs[8]/100
	bend := depth * min(0.15*a.reel.at, 0.008*Rate/max(knobs[7], 0.7))
	for i, in := range samples {
		at := a.reel.next(a.time)
		wave := signal.Sine(a.oscillator.next(knobs[7]))
		if i%16 == 0 {
			// the filter breathes with the clock
			a.steep[0].Tune(min(top*signal.Exp2(-3*a.depth.Next(depth)*wave), 14000), 0.6)
		}
		output := ago(a.line, at+follow(&a.bend, bend)*(1+wave))
		output, _, _ = a.steep[0].Process(output)
		// what was squeezed on the way in opens up on the way out
		output = a.still.Process(output * a.let.Next(output))

		s := a.cut(driven[i] + a.back()*output)
		s, _, _ = a.steep[1].Process(s)
		s /= float32(math.Sqrt(float64(a.press.Next(s) + 0.0005)))
		a.line.Write(2 * signal.Tanh(0.5*s))
		samples[i] = a.mix(in, output)
	}
	a.update(len(samples))
}
