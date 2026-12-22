package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	registerSpace("ducked-reverb", "Ducked Reverb", "A big reverb that waits until you stop", -3.8, newDucked,
		Parameter{Name: "amount", Title: "Duck", Unit: "dB", Max: 40, Default: 14},
		Parameter{Name: "threshold", Title: "Threshold", Unit: "dB", Min: -50, Max: -6, Default: -30},
		Parameter{Name: "release", Title: "Return", Unit: "ms", Min: 60, Max: 3000, Default: 400, Log: true},
		secondsKnob("decay", "Decay", 0.5, 10, 4),
		percentKnob("damping", "Damping", 0, 25),
		percentKnob("modulation", "Modulation", 0, 30),
		preDelayKnob(0), lowKnob(120), highKnob(10000), mixKnob(40))
}

// ducked makes way for the guitar: the big tail is pushed down while notes
// sound and comes up in the gaps.
type ducked struct {
	first *diffuser
	tank  *tank
	loud  float32
	cut   float32 // dB
}

func newDucked() space { return &ducked{first: newDiffuser(41), tank: newTank(35, 140)} }

func (d *ducked) play(left, right, knobs []float32, _ *Context) {
	seconds := float32(len(left)) / Rate
	d.loud *= signal.Exp2(-seconds / 0.03)
	for i, v := range left {
		d.loud = max(d.loud, v, -v, right[i], -right[i])
	}
	d.first.play(left, right, 0.7, knobs[3])
	d.tank.play(left, right, tuning{size: 1, decay: knobs[3], bass: 1.1, damp: damping(knobs[4]), depth: moving(knobs[5]), rate: 0.8, blur: 0.6})
	// all of it from 9 dB above the threshold on
	over := 6.0206*signal.Log2(d.loud) - knobs[1]
	cut := knobs[0] * min(max(over/9, 0), 1)
	speed := seconds / 0.008
	if cut < d.cut {
		speed = 2 * seconds / (knobs[2] / 1000)
	}
	cut = d.cut + min(speed, 1)*(cut-d.cut)
	ramp(left, right, signal.Gain(-d.cut), signal.Gain(-cut))
	d.cut = cut
}
