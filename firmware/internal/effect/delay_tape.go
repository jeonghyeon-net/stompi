package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "tape", Title: "Tape Echo", Group: "delay",
		About: "Three heads, wow, flutter and worn tape",
		New:   newTape, Params: echoKnobs(480, 60, 60, cutKnobs(60, 9000,
			switchKnob("heads", "Heads", 2, "one", "halves", "gallop", "thirds", "quarters"),
			percentKnob("wow", "Wow", 0, 35),
			percentKnob("flutter", "Flutter", 0, 30),
			percentKnob("age", "Age", 0, 35),
			Param{Name: "drive", Title: "Drive", Unit: "dB", Min: -6, Max: 24, Default: 8},
		)...)})
}

// reach is where the heads of a tape echo stand, as shares of its time, and
// playing is how loud each choice plays them.
var (
	reach   = [6]float32{1.0 / 4, 1.0 / 3, 1.0 / 2, 2.0 / 3, 3.0 / 4, 1}
	playing = [5][6]float32{
		{0, 0, 0, 0, 0, 1},
		{0, 0, 0.8, 0, 0, 0.8},
		{0, 0, 0, 0, 0.8, 0.8},
		{0, 0.7, 0, 0.7, 0, 0.7},
		{0.6, 0, 0.6, 0, 0.6, 0.6},
	}
)

// tape is a loop of tape past up to four heads. Its speed wanders and
// flutters, and the tape saturates; an old one is dull and drops out.
type tape struct {
	echo
	cuts
	line               *signal.Delay
	reel               reel
	heads              [6]signal.Smooth
	slow, fast         signal.Oscillator
	drift, drops       drift
	wow, flutter, worn signal.Smooth
	preamp             preamp
	dull               [2]signal.OnePole
	age                tuned
	bump               signal.Section
	still              signal.OffsetBlocker
	out                [MaxFrames]float32
}

func newTape() Block {
	t := &tape{line: newLine(1), drift: drift{seed: 1}, drops: drift{seed: 7}, preamp: newPreamp(0.2)}
	t.bump.Set(signal.Bell.At(95, 0.9, 4))
	return t
}

func (t *tape) Process(x, p []float32, c *Context) {
	if t.asleep(x, x, p, c) {
		return
	}
	t.tune(p[4], p[5])
	heads := &playing[choice(p[6], len(playing))]
	wow, flutter, age := p[7]/100, p[8]/100, p[9]/100
	hz := t.age.next(14000 * signal.Exp2(-3.3*age))
	for i := range t.dull {
		t.dull[i].Tune(hz)
	}
	driven := t.preamp.drive(x, signal.Gain(p[10]))
	out := t.out[:len(x)]
	for i := range x {
		w, f := follow(&t.wow, wow), follow(&t.flutter, flutter)
		at := t.reel.next(t.time)
		// both wander more on a long tape than on a short one, which they
		// must not outrun
		bend := min(0.12*at, 0.028*Rate) * w * w * (1 + 0.6*signal.Sine(t.slow.Next(0.55)) + 0.4*t.drift.next())
		shake := f * (1 + signal.Sine(t.fast.Next(6.7)))
		bend += min(0.02*at, 0.0015*Rate) * shake
		var y, loop float32
		for h := range t.heads {
			if g := t.heads[h].Next(heads[h]); g > 1e-4 {
				v := g * ago(t.line, max(reach[h]*at+bend, 2))
				y += v
				loop += g * v
			}
		}
		drop := t.drops.next()
		y *= (1 - 0.9*t.worn.Next(age)*max(drop-0.1, 0)) * (1 - 0.35*shake)

		s := signal.Tanh(t.cut(driven[i] + t.back()*loop))
		for i := range t.dull {
			s, _ = t.dull[i].Process(s)
		}
		t.line.Write(s)
		out[i] = y
	}
	signal.Filter(out, &t.bump)
	for i, y := range out {
		x[i] = t.mix(x[i], t.still.Process(y))
	}
	t.update(len(x))
}
