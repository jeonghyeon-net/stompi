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
// a chord melts rather than crackles. Squash evens the playing out before them, and
// holds the pick down after them, so that the note rises behind it.
type warmDrive struct {
	drive
	coupling, between, dull signal.OnePole
	low, high, body, top    section
	gain, squash            signal.Smooth
	load, late              signal.Envelope
	pushes                  [MaxFrames]float32
	first, last             uneven
}

func newWarmDrive() Block {
	warm := &warmDrive{coupling: pole(70, 1), between: pole(60, 4), dull: pole(2200, 4)}
	warm.load.Times(0.004, 0.15)
	warm.late.Times(0.25, 0.15)
	return warm
}

func (w *warmDrive) Process(samples, knobs []float32, _ *Context) {
	w.low.aim(signal.LowShelf, 220, 0.7071, knobs[1])
	w.high.aim(signal.HighShelf, 1500, 0.6, knobs[2]-2)
	w.body.aim(signal.Bell, 450, 0.6, 5)
	w.top.aim(signal.LowPass, 3800, 0.7071, 0)
	w.part(samples, knobs)
	w.coupling.HighPass(samples)
	gain := turned(knobs[0], 5, 90)
	for i, v := range samples {
		load, late := w.load.Next(v), w.late.Next(v)
		amount := w.squash.Next(0.0004 * knobs[3] * knobs[3])
		samples[i] *= w.gain.Next(gain) * (1 + amount) / (1 + amount*load/0.02)
		w.pushes[i] = 1 / (1 + 0.075*amount*max(load-late, 0)/(0.01+late))
	}
	values := w.up(samples)
	w.first.process(values, 0.35)
	w.between.HighPass(values)
	w.dull.LowPass(values)
	for i := range values {
		values[i] *= 4
	}
	w.last.process(values, 0.25)
	w.down(samples, values)
	for i, push := range w.pushes[:len(samples)] {
		samples[i] *= push
	}
	filtered(samples, &w.low, &w.high, &w.body, &w.top)
	w.join(samples, knobs, -26+0.02*(knobs[3]-55)-0.06*(knobs[0]-58)-0.2*knobs[1])
}
