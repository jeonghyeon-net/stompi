package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	registerSpace("ducked-reverb", "Ducked Reverb", "A flood that jumps aside at every stroke and pours back in between", -1.5, newDucked,
		Parameter{Name: "amount", Title: "Duck", Unit: "dB", Max: 24, Default: 20},
		Parameter{Name: "threshold", Title: "Threshold", Unit: "dB", Min: -28, Max: -6, Default: -18},
		Parameter{Name: "release", Title: "Return", Unit: "ms", Min: 60, Max: 3000, Default: 600, Log: true},
		secondsKnob("decay", "Decay", 0.5, 12, 7),
		percentKnob("damping", "Damping", 0, 10),
		percentKnob("modulation", "Modulation", 0, 35),
		preDelayKnob(0), lowKnob(100), highKnob(12000, 12000), mixKnob(60))
}

// ducked pumps: each stroke throws the tail down at once, and it comes back in a
// swell while the note rings on.
type ducked struct {
	first   *diffuser
	tank    *tank
	strokes strokes
	onsets  int
	loud    float32
	usual   float32 // how loud the player has been of late, in dB
	last    float32 // seconds since the last onset, and since the last stroke
	since   float32
	before  float32 // how loud it was just now, in dB
	cut     float32 // of what the knob says, and more while it stays down
	level   float32
}

func newDucked() space {
	return &ducked{first: newDiffuser(41), tank: newTank(35, 140), strokes: newStrokes(), usual: -18, level: 1}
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
	loud := 6.0206 * signal.Log2(d.loud+1e-6)
	if loud > d.usual-24 {
		d.usual = max(d.usual+min(seconds/1.5, 1)*(loud-d.usual), -50)
	}
	// a distortion crackles as if it were struck all the time, but a stroke is
	// louder than what was before it
	d.since += seconds
	if d.last += seconds; d.strokes.onsets != d.onsets {
		if d.last > 0.3 || loud > d.before+2.5 {
			d.since = 0
		}
		d.onsets, d.last = d.strokes.onsets, 0
	}
	d.before += min(seconds/0.06, 1) * (loud - d.before)
	// how far each note is above the threshold throws it down, a stroke by as much more;
	// the threshold follows how loud the player usually is
	over := (loud - d.usual - 21.5 - knobs[1]) / 12
	if d.since < 0.03 {
		over++
	}
	// a deep one also holds it down for longer, and lets it come back as a swell
	// above where it was
	deep := knobs[0] * knobs[0] / 576
	hold := 0.15 + 0.85*deep // of its way back, before it moves
	d.cut -= 1000 * (1 + hold) * seconds / knobs[2]
	if over = min(over, 1); over > 0 {
		d.cut = max(d.cut, over*(1+hold))
	}
	d.cut = max(d.cut, 0)
	level := signal.Gain(6*deep - (knobs[0]+6*deep)*min(d.cut, 1))
	level = d.level + min(seconds/0.004, 1)*(level-d.level)
	ramp(left, right, d.level, level)
	d.level = level
}
