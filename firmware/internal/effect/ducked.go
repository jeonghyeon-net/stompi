package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	registerSpace("ducked-reverb", "Ducked Reverb", "A flood that jumps aside at every stroke and pours back in between", 1.5, newDucked,
		Parameter{Name: "amount", Title: "Duck", Unit: "dB", Max: 48, Default: 30},
		Parameter{Name: "threshold", Title: "Threshold", Unit: "dB", Min: -50, Max: -6, Default: -40},
		Parameter{Name: "release", Title: "Return", Unit: "ms", Min: 60, Max: 3000, Default: 450, Log: true},
		secondsKnob("decay", "Decay", 0.5, 12, 7),
		percentKnob("damping", "Damping", 0, 10),
		percentKnob("modulation", "Modulation", 0, 35),
		preDelayKnob(0), lowKnob(100), highKnob(12000), mixKnob(60))
}

// ducked pumps: each stroke throws the tail down at once, and it comes back in a
// swell, under the note if that rings on for long enough.
type ducked struct {
	first   *diffuser
	tank    *tank
	strokes strokes
	onsets  int
	loud    float32
	cut     float32 // dB, of what the knob says from 0 to 1
	level   float32
}

func newDucked() space {
	return &ducked{first: newDiffuser(41), tank: newTank(35, 140), strokes: newStrokes(), level: 1}
}

// color leaves room for the guitar in the middle.
func (d *ducked) color() [2]signal.Curve {
	return [2]signal.Curve{signal.Bell.At(700, 0.6, -9), signal.HighShelf.At(3000, 0.7, 5)}
}

func (d *ducked) play(left, right, knobs []float32, _ *Context) {
	seconds := float32(len(left)) / Rate
	d.loud *= signal.Exp2(-seconds / 0.03)
	for i, v := range left {
		d.loud = max(d.loud, v, -v, right[i], -right[i])
		d.strokes.next(0.5 * (v + right[i]))
	}
	d.first.play(left, right, 0.7, knobs[3])
	d.tank.play(left, right, tuning{size: 1, decay: knobs[3], bass: 1.1, damp: damping(knobs[4]), depth: moving(knobs[5]), rate: 0.8, blur: 0.6})
	const hold = 1.25 // it stays down for a quarter of its way back
	if d.cut = max(d.cut-1000*hold*seconds/knobs[2], 0); d.strokes.onsets != d.onsets {
		if d.onsets = d.strokes.onsets; d.loud > signal.Gain(knobs[1]) {
			d.cut = hold
		}
	}
	level := signal.Gain(-knobs[0] * min(d.cut, 1))
	level = d.level + min(seconds/0.004, 1)*(level-d.level)
	ramp(left, right, d.level, level)
	d.level = level
}
