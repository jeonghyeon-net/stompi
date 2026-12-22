package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/dsp"
)

func init() {
	register(&Kind{Name: "lofi", Title: "Lo-Fi Delay", Group: "delay",
		About: "Crushed, wobbling repeats of an old sampler",
		New:   newLofi, Params: echoKnobs(280, 70, 65, cutKnobs(150, 12000,
			Param{Name: "bits", Title: "Bits", Min: 1, Max: 6, Default: 3},
			Param{Name: "rate", Title: "Sample rate", Unit: "Hz", Min: 1000, Max: 24000, Default: 6000, Log: true},
			percentKnob("wow", "Wow", 0, 40),
		)...)})
}

// lofi samples its repeats again each time around, with few bits and at a low
// rate, from a player that runs unevenly.
type lofi struct {
	echo
	cuts
	line  *dsp.Delay
	reel  reel
	still dsp.DCBlocker
	soft  [2]dsp.SVF
	level dsp.Envelope
	clock float32
	held  float32
	rate  tuned
	drift drift
	slow  dsp.LFO
	wow   dsp.Smooth
}

func newLofi() Block {
	f := &lofi{line: newLine(1), drift: drift{seed: 3}}
	f.level.Times(0.0005, 0.05)
	return f
}

func (f *lofi) Process(x, p []float32, c *Context) {
	if f.asleep(x, x, p, c) {
		return
	}
	f.tune(p[4], p[5])
	rate := f.rate.next(p[7])
	f.soft[0].Tune(0.45*rate, 0.707)
	f.soft[1].Tune(0.7*rate, 0.707)
	// the steps are finer for a quiet sound, so that no repeat ends in a
	// sputter
	steps := float32(math.Exp2(float64(p[6]) - 1))
	wow := p[8] / 100
	for i, in := range x {
		at := f.reel.next(f.time)
		sway := follow(&f.wow, wow) * (0.4*dsp.Sine(f.slow.Next(1.3)) + 0.6*f.drift.next())
		y := ago(f.line, at+min(0.1*at, 0.024*Rate)*(1+sway))
		s, _, _ := f.soft[0].Process(f.cut(in + f.back()*y))
		level := float32(math.Sqrt(float64(f.level.Next(s) + 1e-5)))
		if f.clock += min(rate/Rate*dsp.Exp2(-3*sway), 1); f.clock >= 1 {
			f.clock--
			v := float32(math.Round(float64(s/level*steps))) / steps * level
			f.held = min(max(v, -f.level.Level), f.level.Level)
		}
		s, _, _ = f.soft[1].Process(f.held)
		f.line.Write(dsp.Bound(s))
		x[i] = f.mix(in, f.still.Process(y*(1-min(1.8*max(sway, 0), 1))))
	}
	f.update(len(x))
}
