package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "recorder-drive", Title: "Recorder Drive", Group: "drive",
		About: "Straight into a little tape recorder, far into the red",
		New:   newRecorderDrive,
		Parameters: driveParameters(percentKnob("record", "Record level", 0, 38), percentKnob("automatic", "Automatic level", 0, 80),
			percentKnob("age", "Age", 0, 17), percentKnob("tone", "Tone", 0, 37))})
}

// recorderDrive is the preamplifier of a portable recorder: two germanium
// transistors that bend unevenly, and an automatic level that ducks under each pick
// and then pulls the rest of the note up. Age closes the band around the middles.
type recorderDrive struct {
	drive
	coupling, between, dull signal.OnePole
	low, box, high          section
	fast                    signal.Envelope
	gain, automatic         signal.Smooth
	first, last             uneven
}

func newRecorderDrive() Block {
	recorder := &recorderDrive{coupling: pole(60, 1), between: pole(90, 4), dull: pole(7000, 4)}
	recorder.fast.Times(0.02, 0.3)
	return recorder
}

func (r *recorderDrive) Process(samples, knobs []float32, _ *Context) {
	r.low.aim(signal.HighPass, turned(knobs[2], 40, 200), 0.7071, 0)
	r.box.aim(signal.Bell, 1100, 0.6, 0.12*knobs[2])
	r.high.aim(signal.LowPass, turned(knobs[3], 1200, 8000), 0.9, 0)
	r.part(samples, knobs)
	r.coupling.HighPass(samples)
	gain := turned(knobs[0], 9, 150)
	for i, v := range samples {
		amount := r.automatic.Next(knobs[1] / 100)
		loud := r.fast.Next(v)
		samples[i] = v * r.gain.Next(gain) * (1 - amount + amount*0.022/(loud+0.006))
	}
	values := r.up(samples)
	r.first.process(values, 0.8)
	r.between.HighPass(values)
	r.dull.LowPass(values)
	for i := range values {
		values[i] *= 2.5
	}
	r.last.process(values, 0.5)
	r.down(samples, values)
	filtered(samples, &r.low, &r.box, &r.high)
	r.join(samples, knobs, -20-0.15*(knobs[0]-38)+0.03*(knobs[1]-80))
}
