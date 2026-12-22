package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	p := echoKnobs(330, 60, 60, cutKnobs(60, 3000,
		Param{Name: "drive", Title: "Drive", Unit: "dB", Max: 30, Default: 10},
		sweepRate(0.1, 8, 0.8),
		percentKnob("depth", "Depth", 0, 60),
	)...)
	p[2].Max = 120 // past 100 it sings on its own
	p[5].Min, p[5].Max = 800, 8000
	register(&Kind{Name: "analog", Title: "Analog Delay", Group: "delay",
		About: "Dark, warm repeats that melt together",
		New:   newAnalog, Params: p})
}

// analog is a bucket brigade: a compander squeezes the sound into a chain of
// capacitors and lets it out again. The longer the time, the slower its clock,
// and the darker the filters that keep the clock out.
type analog struct {
	echo
	cuts
	line        *signal.Delay
	reel        reel
	steep       [2]signal.StateVariable
	press, let  signal.Envelope
	lfo         lfo
	depth, bend signal.Smooth
	preamp      preamp
	still       signal.OffsetBlocker
}

func newAnalog() Block {
	a := &analog{line: newLine(1), lfo: newLFO(0.8), preamp: newPreamp(0)}
	a.press.Times(0.004, 0.06)
	a.let.Times(0.004, 0.06)
	return a
}

func (a *analog) Process(x, p []float32, c *Context) {
	if a.asleep(x, x, p, c) {
		return
	}
	a.reel.next(a.time)
	clock := min(max(float32(math.Sqrt(float64(0.33*Rate/a.reel.at))), 0.35), 3)
	a.tune(p[4], min(p[5]*clock, 12000))
	top := 1.3 * a.most.hz
	a.steep[1].Tune(top, 0.6)
	driven, depth := a.preamp.drive(x, signal.Gain(p[6])), p[8]/100
	bend := depth * min(0.15*a.reel.at, 0.008*Rate/max(p[7], 0.7))
	for i, in := range x {
		at := a.reel.next(a.time)
		wave := signal.Sine(a.lfo.next(p[7]))
		if i%16 == 0 {
			// the filter breathes with the clock
			a.steep[0].Tune(min(top*signal.Exp2(-3*a.depth.Next(depth)*wave), 14000), 0.6)
		}
		y := ago(a.line, at+follow(&a.bend, bend)*(1+wave))
		y, _, _ = a.steep[0].Process(y)
		// what was squeezed on the way in opens up on the way out
		y = a.still.Process(y * a.let.Next(y))

		s := a.cut(driven[i] + a.back()*y)
		s, _, _ = a.steep[1].Process(s)
		s /= float32(math.Sqrt(float64(a.press.Next(s) + 0.0005)))
		a.line.Write(2 * signal.Tanh(0.5*s))
		x[i] = a.mix(in, y)
	}
	a.update(len(x))
}
