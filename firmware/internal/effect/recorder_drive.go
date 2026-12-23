package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "recorder-drive", Title: "Recorder Drive", Group: "drive",
		About: "Straight into a pocket tape recorder: a small box that pumps and crunches",
		New:   newRecorderDrive,
		Parameters: driveParameters(percentKnob("record", "Record level", 0, 60), percentKnob("automatic", "Automatic level", 0, 75),
			percentKnob("age", "Age", 0, 45), percentKnob("tone", "Tone", 0, 50))})
}

// recorderDrive is the preamplifier of a portable recorder, two germanium transistors
// that bend unevenly, and its tape, which takes the highs in first and the lows above
// their weight. Its automatic level grabs a pick at once and lets go within a second,
// so that every note ducks and then comes up from behind. Age closes the band around
// the middles.
type recorderDrive struct {
	drive
	hush                           hush
	coupling, between, crisp, dull signal.OnePole
	low, bump, box, high           section
	smooth                         section
	hiss                           signal.OnePole
	pick                           signal.Envelope
	strike                         strike
	ducks                          [MaxFrames]float32
	gain, automatic                signal.Smooth
	first, last                    uneven
}

func newRecorderDrive() Block {
	recorder := &recorderDrive{hush: newHush(), coupling: pole(60, 1), between: pole(90, 4), crisp: pole(3000, 4), dull: pole(6000, 4), hiss: pole(2000, 1), strike: newStrike(0.2)}
	recorder.pick.Times(0.004, 0.4)
	return recorder
}

func (r *recorderDrive) Process(samples, knobs []float32, _ *Context) {
	r.low.aim(signal.HighPass, turned(knobs[2], 60, 700), 0.8, 0)
	r.bump.aim(signal.Bell, 110, 0.8, 3)
	r.box.aim(signal.Bell, 1300, 1, 4+0.12*knobs[2])
	r.smooth.aim(signal.HighShelf, 2500, 0.7071, 0.2*(knobs[3]-50-knobs[2]))
	r.high.aim(signal.LowPass, turned(knobs[3], 700, 10000), 0.9, 0)
	r.hush.hear(samples)
	r.part(samples, knobs)
	r.coupling.HighPass(samples)
	// which does most in its last bit
	left := 1 - knobs[1]/100
	automatic := 0.96 * (1 - left*left)
	record := turned(knobs[0], 1.2, 280)
	for i, v := range samples {
		amount := r.automatic.Next(automatic)
		_, highs := r.hiss.Process(v)
		pick := r.pick.Next(v + 3*highs)
		gain := r.gain.Next(record)
		samples[i] = v * gain * (1 - amount + amount*0.022/(pick+0.006))
		r.ducks[i] = signal.Exp2(-1.75*amount*r.strike.next(v)) * (1 + 170/gain + 0.002*gain)
	}
	values := r.up(samples)
	r.first.process(values, 0.8)
	r.between.HighPass(values)
	for i, v := range values {
		_, crisp := r.crisp.Process(v)
		values[i] = 2.5 * (v + 2*crisp)
	}
	r.dull.LowPass(values)
	r.last.process(values, 0.5)
	r.down(samples, values)
	r.hush.fade(samples)
	for i, duck := range r.ducks[:len(samples)] {
		samples[i] *= duck
	}
	filtered(samples, &r.low, &r.bump, &r.box, &r.smooth)
	filtered(samples, &r.high)
	r.join(samples, knobs, -31.4+7.5*(automatic-0.8)-0.028*(knobs[2]-17))
}
