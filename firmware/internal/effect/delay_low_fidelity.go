package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "low-fidelity-delay", Title: "Low-Fidelity Delay", Group: "delay",
		About: "Crunching, wobbling repeats out of a broken toy sampler",
		New:   newLowFidelity, Parameters: echoKnobs(360, 58, 58, cutKnobs(350, 5000,
			Parameter{Name: "bits", Title: "Bits", Min: 1, Max: 5, Default: 2.6, Log: true},
			Parameter{Name: "rate", Title: "Sample rate", Unit: "Hz", Min: 1000, Max: 24000, Default: 4200, Log: true},
			percentKnob("wow", "Wow", 0, 50),
		)...)})
}

// lowFidelity samples its repeats again each time around, with few bits and at a low
// rate, from a player that runs unevenly.
type lowFidelity struct {
	echo
	cuts
	line  *signal.Delay
	reel  reel
	still signal.OffsetBlocker
	soft  [2]signal.StateVariable
	level signal.Envelope
	clock float32
	held  float32
	rate  tuned
	drift drift
	slow  signal.Oscillator
	wow   signal.Smooth
}

func newLowFidelity() Block {
	lowFidelity := &lowFidelity{line: newLine(1), drift: drift{seed: 3}}
	lowFidelity.allowed = 0.7
	lowFidelity.level.Times(0.0005, 0.05)
	return lowFidelity
}

func (f *lowFidelity) Process(samples, knobs []float32, context *Context) {
	if f.asleep(samples, samples, knobs, context) {
		return
	}
	f.tune(knobs[4], knobs[5])
	rate := f.rate.next(knobs[7])
	f.soft[0].Tune(0.45*rate, 0.707)
	f.soft[1].Tune(0.7*rate, 0.707)
	// the steps are finer for a quiet sound, so that no repeat ends in a
	// sputter
	steps := float32(math.Exp2(float64(knobs[6]) - 1))
	wow := knobs[8] * knobs[8] / 10000
	for i, in := range samples {
		at := f.reel.next(f.time, 0.2)
		sway := follow(&f.wow, wow) * (0.4*signal.Sine(f.slow.Next(1.3)) + 0.6*f.drift.next())
		output := ago(f.line, at+min(0.1*at, 0.02*Rate)*(1+sway))
		soft, _, _ := f.soft[0].Process(f.cut(in + f.back()*output))
		level := f.level.Next(soft) + 1e-5
		if f.clock += min(rate/Rate*signal.Exp2(-3*sway), 1); f.clock >= 1 {
			f.clock--
			v := float32(math.Round(float64(soft/level*steps))) / steps * level
			f.held = min(max(v, -f.level.Level), f.level.Level)
		}
		soft, _, _ = f.soft[1].Process(f.held)
		f.line.Write(signal.Bound(soft))
		samples[i] = f.mix(in, 1.7*f.still.Process(output*(1-min(1.5*max(sway, 0), 0.7))))
	}
	f.update(len(samples))
}
