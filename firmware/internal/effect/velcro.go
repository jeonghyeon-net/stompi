package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "gated", Title: "Gated Fuzz", Group: "drive",
		About: "Torn, spitting fuzz that shuts between notes",
		New:   newVelcro,
		Parameters: driveParameters(percentKnob("fuzz", "Fuzz", 0, 50), percentKnob("starve", "Starve", 0, 55),
			Parameter{Name: "gate", Title: "Gate", Unit: "dB", Min: -56, Max: -20, Default: -44},
			percentKnob("squeal", "Squeal", 0, 0),
			Parameter{Name: "pitch", Title: "Squeal pitch", Unit: "Hz", Min: 80, Max: 3000, Default: 500, Log: true})})
}

// velcro is a fuzz on a dying battery. Starve lifts the bias with the loudness
// of what was just played, so that only the tops of the waves come through:
// the tone thins to a rip, and the end of a note tears like velcro. Then the
// gate shuts, and nothing is left. Squeal lets the circuit sing by itself while
// the gate is open, higher the louder the guitar: it fights the note, and takes
// over as it dies.
type velcro struct {
	drive
	coupling            signal.OnePole
	fast, slow          signal.Envelope
	tone                section
	gain, starve, noise signal.Smooth
	pitch               oscillator
	open                float32
	shutter             [MaxFrames]float32
	shut                bool
	half                signal.Half
}

func newVelcro() Block {
	velcro := &velcro{coupling: pole(80, 1), pitch: newOscillator(500), shut: true}
	velcro.fast.Times(0.001, 0.03)
	velcro.slow.Times(0.02, 0.4)
	return velcro
}

func (g *velcro) Process(samples, knobs []float32, _ *Context) {
	g.tone.aim(signal.LowPass, 5000, 0.7071, 0)
	g.part(samples, knobs)
	g.coupling.HighPass(samples)
	gain, gate := turned(knobs[0], 8, 200), signal.Gain(knobs[2])
	for i, value := range samples {
		fast, slow := g.fast.Next(value), g.slow.Next(value)
		// it opens at the gate and shuts 6 dB below
		if fast > gate {
			g.shut = false
		} else if 2*fast < gate {
			g.shut = true
		}
		target := float32(1)
		if g.shut {
			target = 0
		}
		g.open += 0.01 * (target - g.open)
		k := g.gain.Next(gain)
		song := g.noise.Next(knobs[3]/100) * signal.Sine(g.pitch.next(knobs[4]*(0.5+min(4*fast, 2))))
		samples[i] = k*(value-g.starve.Next(knobs[1]/100)*(slow+0.002)) + 1.5*song
		g.shutter[i] = g.open
	}
	values := g.up(samples)
	g.half.Process(values)
	g.down(samples, values)
	for i := range samples {
		samples[i] *= g.shutter[i]
	}
	filtered(samples, &g.tone)
	g.join(samples, knobs, -11.5)
}
