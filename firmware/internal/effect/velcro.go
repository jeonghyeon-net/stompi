package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "gated", Title: "Gated Fuzz", Group: "drive",
		About: "Torn, spitting fuzz that shuts between notes",
		New:   newVelcro,
		Parameters: driveParameters(percentKnob("fuzz", "Fuzz", 0, 50), percentKnob("starve", "Starve", 0, 70),
			Parameter{Name: "gate", Title: "Gate", Unit: "dB", Min: -40, Max: -14, Default: -34},
			percentKnob("squeal", "Squeal", 0, 0),
			Parameter{Name: "pitch", Title: "Squeal pitch", Unit: "Hz", Min: 80, Max: 3000, Default: 500, Log: true})})
}

// velcro is a fuzz on a dying battery. Starve lifts the bias with the loudness
// of what was just played, so that only the tops of the waves come through.
// As the note fades, the bias catches up with them, and it tears like velcro; then the
// gate slams shut, and stays so until the next pick. The gate is how far a note may
// fade, whatever its loudness, and how loud a pick has to be. Squeal lets the circuit sing by
// itself while the gate is open, higher the louder the guitar: it fights the note, and
// takes over as it dies.
type velcro struct {
	drive
	coupling            signal.OnePole
	fast, slow          signal.Envelope
	level               touch
	rip, tone           section
	gain, starve, noise signal.Smooth
	pitch               oscillator
	open                float32
	pick                float32 // how loud the last one was, or 0 while it is shut
	rest                float32 // how quiet it has been since
	shutter             [MaxFrames]float32
	half                signal.Half
}

func newVelcro() Block {
	velcro := &velcro{coupling: pole(180, 1), pitch: newOscillator(500), level: newTouch(0.003, 0.1)}
	velcro.fast.Times(0.001, 0.03)
	velcro.slow.Times(0.02, 0.4)
	return velcro
}

func (g *velcro) Process(samples, knobs []float32, _ *Context) {
	g.rip.aim(signal.Bell, 2200, 0.8, 9)
	g.tone.aim(signal.LowPass, 6000, 0.7071, 0)
	g.part(samples, knobs)
	gain, gate := turned(knobs[0], 8, 200), signal.Gain(knobs[2])
	fade := signal.Gain(0.65*knobs[2] + 2)
	shrill := min(float32(math.Sqrt(float64(500/knobs[4]))), 1)
	for i, value := range samples {
		level := g.level.next(value)
		fast := g.fast.Next(value)
		g.rest = min(g.rest, level)
		picked := fast > 2*level || level > 3*g.rest
		if g.pick > 0 || picked && fast > 0.1*gate {
			g.pick = max(g.pick, level, 0.05*gate)
		}
		if level < fade*g.pick && fast < 2*level {
			g.pick, g.rest = 0, level
		}
		target := float32(1)
		if g.pick == 0 {
			target = 0
		}
		g.open += 0.01 * (target - g.open)
		_, value = g.coupling.Process(value)
		slow := g.slow.Next(max(value, 0))
		tear := min(fade*g.pick/(level+1e-6), 1)
		k := g.gain.Next(gain)
		song := g.noise.Next(knobs[3]/100*shrill) * signal.Sine(g.pitch.next(knobs[4]*(0.5+min(4*fast, 2))))
		starve := g.starve.Next(knobs[1] / 100)
		starve += (1 - starve) * 0.8 * tear * tear
		samples[i] = k*(value-starve*(slow+0.0005)) + 1.5*song
		g.shutter[i] = g.open
	}
	values := g.up(samples)
	g.half.Process(values)
	g.down(samples, values)
	for i := range samples {
		samples[i] *= g.shutter[i]
	}
	filtered(samples, &g.rip, &g.tone)
	g.join(samples, knobs, -12)
}

// Without a squeal there is no pitch to turn.
func (*velcro) works(knob int, _ bool, knobs func(int) float32) bool {
	return knob != 4 || knobs(3) > 0
}
