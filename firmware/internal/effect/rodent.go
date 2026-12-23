package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "rodent", Title: "Hard Distortion", Group: "drive",
		About:      "A thick chest and a torn rasp over it, and no middles between them",
		New:        newRodent,
		Parameters: driveParameters(percentKnob("gain", "Gain", 0, 70), percentKnob("filter", "Filter", 0, 45), percentKnob("slew", "Slew", 0, 25))})
}

// rodent is an old op-amp with far too much gain and diodes to ground, after
// Yeh's thesis: two legs, from 60 Hz and from 1.5 kHz, feed the gain, and the
// amplifier's band narrows as the gain rises. It is slow, too: it cannot move
// faster than its slew rate, which turns fast waves into triangles, the more so
// the higher the slew knob. Around it are a chest and a rasp, with a hole between them. The filter closes from bright to dark.
type rodent struct {
	drive
	hush                        hush
	leg1, leg2, width, dull     signal.OnePole
	growl, hollow, rasp, filter section
	gain, slew                  signal.Smooth
	at                          float32
	clip                        signal.Clip
}

func newRodent() Block {
	return &rodent{hush: newHush(), leg1: pole(60, 1), leg2: pole(1539, 1), dull: pole(8000, 4)}
}

func (r *rodent) Process(samples, knobs []float32, _ *Context) {
	r.growl.aim(signal.Bell, 230, 0.7, 8)
	r.hollow.aim(signal.Bell, 800, 0.9, -14)
	r.rasp.aim(signal.Bell, 2300, 1, 10)
	r.filter.aim(signal.LowPass, turned(knobs[1], 14000, 475), 0.6, 0)
	// the resistance of the gain knob, from 100 Ω to 100 kΩ, over the legs'
	ohms := turned(knobs[0], 1000, 100e3)
	r.hush.hear(samples)
	r.part(samples, knobs)
	// an op-amp of 1 MHz gain-bandwidth
	r.width.Tune(1e6 / (1 + r.gain.Value*(1.0/560+1.0/47)))
	for i, v := range samples {
		g := r.gain.Next(ohms)
		_, h1 := r.leg1.Process(v)
		_, h2 := r.leg2.Process(v)
		samples[i], _ = r.width.Process(2 * (v + g*(h1/560+h2/47)))
	}
	values := r.up(samples)
	r.clip.Process(values)
	r.dull.LowPass(values)
	most := turned(knobs[2], 0.4, 0.006)
	for i, to := range values {
		r.at += r.slew.Next(most) * signal.Bent(to-r.at)
		values[i] = r.at
	}
	r.down(samples, values)
	r.hush.fade(samples)
	filtered(samples, &r.growl, &r.hollow, &r.rasp, &r.filter)
	r.join(samples, knobs, -24.6)
}
