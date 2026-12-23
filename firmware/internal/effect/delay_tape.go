package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	parameters := echoKnobs(480, 78, 65, cutKnobs(100, 5000,
		switchKnob("heads", "Heads", 0, "one", "halves", "gallop", "thirds", "quarters"),
		percentKnob("wow", "Wow", 0, 50),
		percentKnob("flutter", "Flutter", 0, 22),
		percentKnob("age", "Age", 0, 40),
		Parameter{Name: "drive", Title: "Drive", Unit: "dB", Min: -6, Max: 36, Default: 18},
	)...)
	parameters[2].Max = 120 // past 100 it sings on its own
	register(&Kind{Name: "tape", Title: "Tape Echo", Group: "delay",
		About: "Fat, saturated repeats that waver on worn tape",
		New:   newTape, Parameters: parameters})
}

// reach is where the heads of a tape echo stand, as shares of its time, and
// playing is how loud each choice plays them: all together as loud as one.
var (
	reach   = [6]float32{1.0 / 4, 1.0 / 3, 1.0 / 2, 2.0 / 3, 3.0 / 4, 1}
	playing = [5][6]float32{
		{0, 0, 0, 0, 0, 1},
		{0, 0, 0.71, 0, 0, 0.71},
		{0, 0, 0, 0, 0.71, 0.71},
		{0, 0.58, 0, 0.58, 0, 0.58},
		{0.5, 0, 0.5, 0, 0.5, 0.5},
	}
)

// tapeFull is the level at which the tape is full: each pass squeezes a repeat more.
const tapeFull = 0.35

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
	preamplifier       preamplifier
	rasp               rasp
	dull               [2]signal.OnePole
	age                tuned
	bump               signal.Section
	still              signal.OffsetBlocker
	out                [MaxFrames]float32
}

func newTape() Block {
	tape := &tape{line: newLine(1), drift: drift{seed: 1}, drops: drift{seed: 7}, preamplifier: newPreamplifier(0.2)}
	tape.restraint.most = 0.38 // as loud for a soft guitar as for a loud one
	tape.bump.Set(signal.Bell.At(130, 0.8, 5))
	return tape
}

func (t *tape) Process(samples, knobs []float32, context *Context) {
	if t.asleep(samples, samples, knobs, context) {
		return
	}
	t.tune(knobs[4], knobs[5])
	heads := &playing[choice(knobs[6], len(playing))]
	wow, flutter, age := knobs[7]/100, knobs[8]/100, knobs[9]/100
	frequency := t.age.next(14000 * signal.Exp2(-4*age))
	for i := range t.dull {
		t.dull[i].Tune(frequency)
	}
	gain := signal.Gain(knobs[10])
	driven := t.preamplifier.drive(samples, gain)
	out := t.out[:len(samples)]
	for i := range samples {
		wowed, fluttered := follow(&t.wow, wow), follow(&t.flutter, flutter)
		at := t.reel.next(t.time, 0.5)
		// both wander more on a long tape than on a short one, which they
		// must not outrun
		bend := min(0.12*at, 0.03*Rate) * wowed * wowed * (1 + 0.6*signal.Sine(t.slow.Next(0.55)) + 0.4*t.drift.next())
		shake := fluttered * fluttered * (1 + signal.Sine(t.fast.Next(6.7)))
		bend += min(0.02*at, 0.0022*Rate) * shake
		var output, loop float32
		for h := range t.heads {
			if g := t.heads[h].Next(heads[h]); g > 1e-4 {
				v := g * ago(t.line, max(reach[h]*at+bend, 2))
				output += v
				loop += g * v
			}
		}
		drop := t.drops.next()
		output *= (1 - 0.95*t.worn.Next(age)*max(drop-0.1, 0)) * (1 - 0.35*shake)

		s := tapeFull * signal.Tanh(t.cut(driven[i]+t.back()*loop)/tapeFull)
		for i := range t.dull {
			s, _ = t.dull[i].Process(s)
		}
		t.line.Write(s)
		out[i] = output
	}
	signal.Filter(out, &t.bump)
	for i, y := range out {
		samples[i] = t.mix(samples[i], 0.54*t.rasp.next(t.still.Process(y), gain))
	}
	t.update(len(samples))
}
