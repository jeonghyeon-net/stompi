package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/dsp"

func init() {
	register(&Kind{Name: "vibrato", Title: "Vibrato", Group: "modulation",
		New: func() Block { return newVibrato() },
		Params: []Param{
			sweepRate(0.1, 12, 5),
			sweepSync,
			percentKnob("depth", "Depth", 0, 30),
			switchKnob("voicing", "Voicing", 0, "delay", "vibe"),
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// vibe are the frequencies of the four allpass stages of the vibe voicing
// against the swept one: spread, as the capacitors of the old photocell
// phasers were, so that the sweep throbs rather than whooshes.
var vibe = [...]float32{1, 3.3, 0.24, 9}

// vibrato bends the pitch up and down. The delay voicing reads the sound
// from a delay that an LFO sweeps, as a chorus does with nothing dry, and
// sizes the sweep so that depth 100% is a semitone each way at any rate.
// The vibe voicing sweeps four spread allpass stages with a lamp and a photo
// resistor, which bends the pitch less evenly and colors it. At mix 50% the
// vibe becomes a throbbing phaser.
type vibrato struct {
	lfo     lfo
	line    *dsp.Delay
	wet     dsp.Smooth
	voicing crossfade
	lamp    lamp
	stages  [len(vibe)]dsp.Allpass
	depth   dsp.Smooth
	swing   float32 // of the delay, in frames
}

func newVibrato() *vibrato {
	return &vibrato{lfo: newLFO(5), line: dsp.NewDelay(Rate / 40), wet: dsp.Smooth{Value: 1},
		depth: dsp.Smooth{Value: 0.3}, voicing: newCrossfade(0), swing: 0.3 * semitone / (6.2831853 * 5) * Rate}
}

// semitone is how far a semitone is from 1, as a ratio of frequencies.
const semitone = 0.05946

func (v *vibrato) Process(x, p []float32, c *Context) {
	hz := sweepTarget(p[0], p[1], c)
	v.voicing.set(p[3])
	for i := range x {
		phase := v.lfo.next(hz)
		depth := v.depth.Next(p[2] / 100)
		// the pitch moves by 2π f A of the delay's swing A in seconds; a glide
		// of about 100 ms keeps a turned rate from bending it far
		v.swing += 0.0002 * (min(depth*semitone/(6.2831853*v.lfo.hz.Value), 0.01)*Rate - v.swing)
		delayed := v.line.Read(24 + v.swing*(1+dsp.Sine(phase)))
		v.line.Write(x[i])
		light := v.lamp.next(0.5+0.5*dsp.Sine(phase), v.lfo.hz.Value)
		g := dsp.Exp2(9.3 + 2.5*depth*(2*light-1))
		y := x[i]
		for s, k := range vibe {
			y = v.stages[s].Process(y, dsp.AllpassGain(g*k))
		}
		var out [2]float32
		for j, voicing := range [...]int{v.voicing.from, v.voicing.to} {
			if voicing == 0 {
				out[j] = delayed
			} else {
				out[j] = y
			}
		}
		wet := out[0] + v.voicing.next()*(out[1]-out[0])
		x[i] = blend(x[i], wet, v.wet.Next(p[4]/100))
	}
}
