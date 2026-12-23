package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	parameters := echoKnobs(340, 82, 68, cutKnobs(40, 1500,
		Parameter{Name: "drive", Title: "Drive", Unit: "dB", Max: 36, Default: 12},
		sweepRate(0.1, 8, 0.6),
		percentKnob("depth", "Depth", 0, 55),
	)...)
	parameters[2].Max = 120 // past 100 it sings on its own
	parameters[5].Min, parameters[5].Max, parameters[5].OffMost = 500, 8000, false
	register(&Kind{Name: "analog", Title: "Analog Delay", Group: "delay",
		About: "Dark, thick repeats that sink into a warm haze",
		New:   newAnalog, Parameters: parameters})
}

// analog is a bucket brigade: a compander squeezes the sound into a chain of
// capacitors and lets it out again. The longer the time, the slower its clock,
// and the darker the filters that keep the clock out, while the lows pile up.
type analog struct {
	echo
	cuts
	line         *signal.Delay
	reel         reel
	steep        [2]signal.StateVariable
	press, let   signal.Envelope
	warm         signal.Section
	warmed       [MaxFrames]float32
	oscillator   oscillator
	depth, bend  signal.Smooth
	preamplifier preamplifier
	rasp         rasp
	still        signal.OffsetBlocker
}

// quietest is the level in the chain below which the compander no longer works.
const quietest = 0.01

func newAnalog() Block {
	analog := &analog{line: newLine(1), oscillator: newOscillator(0.8), preamplifier: newPreamplifier(0)}
	analog.allowed = 0.6
	analog.press.Times(0.004, 0.06)
	analog.let.Times(0.004, 0.06)
	analog.warm.Set(signal.LowShelf.At(320, 0.7, 9))
	return analog
}

func (a *analog) Process(samples, knobs []float32, context *Context) {
	if a.asleep(samples, samples, knobs, context) {
		return
	}
	a.reel.next(a.time, 0.2)
	clock := min(max(float32(math.Sqrt(float64(0.33*Rate/a.reel.at))), 0.35), 3)
	a.tune(knobs[4], min(knobs[5]*clock, 12000))
	top := 1.3 * a.most.frequency
	a.steep[1].Tune(top, 0.6)
	gain, depth := signal.Gain(knobs[6]), knobs[8]*knobs[8]/10000
	driven := a.preamplifier.drive(samples, gain)
	bend := depth * min(0.15*a.reel.at, 0.016*Rate/max(knobs[7], 0.7))
	wet := a.warmed[:len(samples)]
	for i := range samples {
		at := a.reel.next(a.time, 0.2)
		wave := signal.Sine(a.oscillator.next(knobs[7]))
		if i%16 == 0 {
			// the filter breathes with the clock
			a.steep[0].Tune(min(top*signal.Exp2(-2.6*a.depth.Next(depth)*wave), 14000), 0.6)
		}
		output := ago(a.line, at+follow(&a.bend, bend)*(1+wave))
		output, _, _ = a.steep[0].Process(output)
		// what was squeezed on the way in opens up on the way out, by just as much
		opened := output * (a.let.Level + quietest)
		a.let.Next(output)
		output = a.still.Process(opened)

		s := a.cut(driven[i] + a.back()*output)
		s, _, _ = a.steep[1].Process(s)
		s = 1.4 * signal.Tanh(s/(1.4*(a.press.Level+quietest)))
		a.press.Next(s)
		a.line.Write(s)
		wet[i] = output
	}
	signal.Filter(wet, &a.warm)
	for i, y := range wet {
		samples[i] = a.mix(samples[i], 0.38*a.rasp.next(y, gain))
	}
	a.update(len(samples))
}
