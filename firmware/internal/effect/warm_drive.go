package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "warm-drive", Title: "Warm Drive", Group: "drive",
		About: "Smooth and round, with as much bass as you like",
		New:   newWarmDrive,
		Parameters: driveParameters(percentKnob("gain", "Gain", 0, 58), Parameter{Name: "bass", Title: "Bass", Unit: "dB", Min: -15, Max: 15, Default: 1},
			Parameter{Name: "treble", Title: "Treble", Unit: "dB", Min: -15, Max: 15, Default: 3}, percentKnob("squash", "Squash", 0, 55))})
}

// warmDrive bends in two gentle steps with nothing sharp left between them, so that
// a chord melts rather than crackles. Squash holds the pick down after them and lets
// the note rise behind it.
type warmDrive struct {
	drive
	coupling, between, dull signal.OnePole
	low, high, body, top    section
	gain, squash            signal.Smooth
	load                    signal.Envelope
	loads                   [MaxFrames]float32
	first, last             uneven
}

func newWarmDrive() Block {
	warm := &warmDrive{coupling: pole(70, 1), between: pole(60, 4), dull: pole(2200, 4)}
	warm.load.Times(0.008, 0.15)
	return warm
}

func (w *warmDrive) Process(samples, knobs []float32, _ *Context) {
	w.low.aim(signal.LowShelf, 220, 0.7071, knobs[1])
	w.high.aim(signal.HighShelf, 1500, 0.6, knobs[2]-2)
	w.body.aim(signal.Bell, 450, 0.6, 5)
	w.top.aim(signal.LowPass, 3800, 0.7071, 0)
	w.part(samples, knobs)
	w.coupling.HighPass(samples)
	loads := w.loads[:len(samples)]
	for i, v := range samples {
		loads[i] = w.load.Next(v)
	}
	w.gain.Scale(samples, turned(knobs[0], 5, 90))
	values := w.up(samples)
	w.first.process(values, 0.35)
	w.between.HighPass(values)
	w.dull.LowPass(values)
	for i := range values {
		values[i] *= 4
	}
	w.last.process(values, 0.25)
	w.down(samples, values)
	for i, load := range loads {
		amount := w.squash.Next(0.0003 * knobs[3] * knobs[3])
		samples[i] *= (1 + amount) / (1 + amount*load/0.04)
	}
	filtered(samples, &w.low, &w.high, &w.body, &w.top)
	w.join(samples, knobs, -27.5-0.06*(knobs[0]-58)-0.2*knobs[1])
}
