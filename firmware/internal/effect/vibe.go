package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "vibe", Title: "Photo Vibe", Group: "modulation",
		About: "A lamp and four photocells: throbbing and deep",
		New:   func() Block { return wide(&vibe{lfo: newLFO(1.4)}) },
		Params: []Param{
			sweepRate(0.1, 12, 1.4),
			sweepSync,
			percentKnob("depth", "Depth", 0, 75),
			switchKnob("mode", "Mode", 0, "chorus", "vibrato"),
			{Name: "center", Title: "Lamp", Unit: "Hz", Min: 250, Max: 2500, Default: 550, Log: true},
			percentKnob("throb", "Throb", 0, 60),
			spreadKnob(20),
		}})
}

// photocells are the frequencies of the four allpass stages against the swept
// one, as far apart as the capacitors of the old photocell phasers were, so
// that the sweep throbs rather than whooshes.
var photocells = [...]float32{1, 3.3, 0.24, 9}

// vibe is one lamp in the middle of four photo resistors: it flares up quickly
// and dims slowly, and with it go the phase and the level.
type vibe struct {
	lfo   lfo
	knobs eased
	sides [2]struct {
		lamp   lamp
		gains  [len(photocells)]slide
		stages [len(photocells)]signal.Allpass
		mix    mixer
	}
}

func (v *vibe) ProcessStereo(l, r, p []float32, c *Context) {
	hz := sweepTarget(p[0], p[1], c)
	for len(l) > 0 {
		n := min(len(l), span)
		phase, k := v.lfo.span(hz, n), v.knobs.span(p)
		depth, throb, dry := k[2]/100, k[5]/100, 1-k[3]
		for s, x := range [2][]float32{l[:n], r[:n]} {
			side := &v.sides[s]
			light := side.lamp.next(0.5+0.5*signal.Sine(phase+float32(s)*k[6]/200), v.lfo.hz.Value*float32(n))
			at := k[4] * signal.Exp2(2.6*depth*(2*light-1))
			for i := range side.gains {
				side.gains[i].to(signal.AllpassGain(at*photocells[i]), n)
			}
			level := 1.2 - throb*(1-light)
			side.mix.to(level*dry, level*(1-0.15*dry), n)
			for i, d := range x {
				y := d
				for j := range side.stages {
					y = side.stages[j].Process(y, side.gains[j].next())
				}
				x[i] = side.mix.next(d, y)
			}
		}
		l, r = l[n:], r[n:]
	}
}
