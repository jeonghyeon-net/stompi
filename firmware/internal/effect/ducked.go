package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	registerSpace("ducked-reverb", "Ducked Reverb", "A big reverb that waits until you stop", newDucked,
		Param{Name: "amount", Title: "Duck", Unit: "dB", Max: 40, Default: 16},
		Param{Name: "threshold", Title: "Threshold", Unit: "dB", Min: -50, Max: -6, Default: -32},
		Param{Name: "release", Title: "Return", Unit: "ms", Min: 60, Max: 3000, Default: 400, Log: true},
		secondsKnob("decay", "Decay", 0.5, 10, 4),
		percentKnob("damping", "Damping", 0, 25),
		percentKnob("modulation", "Modulation", 0, 50),
		preKnob(0), lowKnob(120), highKnob(10000), mixKnob(65))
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

func (d *ducked) play(l, r, p []float32, _ *Context) {
	seconds := float32(len(l)) / Rate
	d.loud *= signal.Exp2(-seconds / 0.03)
	for i, v := range l {
		d.loud = max(d.loud, v, -v, r[i], -r[i])
	}
	d.first.play(l, r, 0.7)
	d.tank.play(l, r, tuning{size: 1, decay: p[3], bass: 1.1, damp: damping(p[4]), depth: moving(p[5]), rate: 0.8, blur: 0.6})
	// all of it from 9 dB above the threshold on
	over := 6.0206*signal.Log2(d.loud) - p[1]
	cut := p[0] * min(max(over/9, 0), 1)
	speed := seconds / 0.008
	if cut < d.cut {
		speed = 2 * seconds / (p[2] / 1000)
	}
	cut = d.cut + min(speed, 1)*(cut-d.cut)
	ramp(l, r, 1.6*signal.Gain(-d.cut), 1.6*signal.Gain(-cut))
	d.cut = cut
}
