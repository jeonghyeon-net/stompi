package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "gated", Title: "Gated Fuzz", Group: "drive",
		About: "Torn, spitting fuzz that shuts between notes",
		New:   newVelcro,
		Params: driveParams(percentKnob("fuzz", "Fuzz", 0, 60), percentKnob("starve", "Starve", 0, 55),
			Param{Name: "gate", Title: "Gate", Unit: "dB", Min: -42, Max: -8, Default: -32},
			percentKnob("squeal", "Squeal", 0, 0),
			Param{Name: "pitch", Title: "Squeal pitch", Unit: "Hz", Min: 80, Max: 3000, Default: 500, Log: true})})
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
	pitch               lfo
	open                float32
	shutter             [MaxFrames]float32
	shut                bool
	half                signal.Half
}

func newVelcro() Block {
	g := &velcro{coupling: pole(80, 1), pitch: newLFO(500), shut: true}
	g.fast.Times(0.001, 0.03)
	g.slow.Times(0.02, 0.4)
	return g
}

func (g *velcro) Process(x, p []float32, _ *Context) {
	g.tone.aim(signal.LowPass, 5000, 0.7071, 0)
	g.part(x, p)
	g.coupling.HighPass(x)
	gain, gate := turned(p[0], 4, 200), signal.Gain(p[2])
	for i, v := range x {
		e, s := g.fast.Next(v), g.slow.Next(v)
		// it opens at the gate and shuts 6 dB below
		if e > gate {
			g.shut = false
		} else if 2*e < gate {
			g.shut = true
		}
		target := float32(1)
		if g.shut {
			target = 0
		}
		g.open += 0.01 * (target - g.open)
		k := g.gain.Next(gain)
		song := g.noise.Next(p[3]/100) * signal.Sine(g.pitch.next(p[4]*(0.5+min(4*e, 2))))
		x[i] = k*(v-g.starve.Next(p[1]/100)*(s+0.02)) + 4*song
		g.shutter[i] = g.open
	}
	v := g.up(x)
	g.half.Process(v)
	g.down(x, v)
	for i := range x {
		x[i] *= g.shutter[i]
	}
	filtered(x, &g.tone)
	g.join(x, p, -10)
}
