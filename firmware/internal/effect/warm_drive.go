package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "warm-drive", Title: "Warm Drive", Group: "drive",
		About: "Creamy and vocal, without an edge: the pick melts and the note rises",
		New:   newWarmDrive,
		Parameters: driveParameters(percentKnob("gain", "Gain", 0, 58), Parameter{Name: "bass", Title: "Bass", Unit: "dB", Min: -15, Max: 15, Default: 1},
			Parameter{Name: "treble", Title: "Treble", Unit: "dB", Min: -15, Max: 15, Default: 3}, percentKnob("squash", "Squash", 0, 65))})
}

// warmDrive bends in two gentle steps with nothing sharp left between them, so that
// a chord melts rather than crackles. Squash evens the playing out before them, and
// holds the pick down after them, so that the note rises behind it.
type warmDrive struct {
	drive
	hush                    hush
	coupling, between, dull signal.OnePole
	low, high, body, top    section
	gain, squash            signal.Smooth
	load                    signal.Envelope
	strike                  strike
	pushes                  [MaxFrames]float32
	first, last             uneven
}

func newWarmDrive() Block {
	warm := &warmDrive{hush: newHush(), coupling: pole(70, 1), between: pole(60, 4), dull: pole(2200, 4), strike: newStrike(0.05)}
	warm.load.Times(0.004, 0.15)
	return warm
}

func (w *warmDrive) Process(samples, knobs []float32, _ *Context) {
	w.low.aim(signal.LowShelf, 220, 0.7071, knobs[1])
	w.high.aim(signal.HighShelf, 1500, 0.6, knobs[2]-2)
	w.body.aim(signal.Bell, 520, 0.9, 9)
	w.top.aim(signal.LowPass, turned(knobs[3], 4800, 1900), 0.7071, 0)
	w.hush.hear(samples)
	w.part(samples, knobs)
	w.coupling.HighPass(samples)
	gain := turned(knobs[0], 5, 90)
	for i, v := range samples {
		load := w.load.Next(v)

		amount := w.squash.Next(0.0007 * knobs[3] * knobs[3])
		samples[i] *= w.gain.Next(gain) * (1 + amount) / (1 + amount*load/0.02)
		w.pushes[i] = signal.Exp2(-0.0125 * knobs[3] * w.strike.next(v))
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
	w.hush.fade(samples)
	for i, push := range w.pushes[:len(samples)] {
		samples[i] *= push
	}
	filtered(samples, &w.low, &w.high, &w.body, &w.top)
	w.join(samples, knobs, -23.1+0.02*(knobs[3]-55)-0.06*(knobs[0]-58)-0.2*knobs[1])
}
