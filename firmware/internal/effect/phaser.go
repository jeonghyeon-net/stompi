package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/dsp"

func init() {
	register(&Kind{Name: "phaser", Title: "Phaser", Group: "modulation",
		New: func() Block { return newPhaser() },
		Params: []Param{
			sweepRate(0.02, 10, 0.5),
			sweepSync,
			percentKnob("depth", "Depth", 0, 70),
			{Name: "center", Title: "Center", Unit: "Hz", Min: 100, Max: 5000, Default: 800, Log: true},
			{Name: "feedback", Title: "Feedback", Unit: "%", Min: -90, Max: 90},
			switchKnob("stages", "Stages", 1, "2", "4", "6", "8", "10", "12"),
			percentKnob("mix", "Mix", 0, 50),
		}})
}

// phaser mixes the sound with itself through a chain of allpass filters,
// whose frequency an LFO sweeps in octaves: where the chain turns the phase
// by half a turn the two cancel, a notch for every two stages. The filters
// are those of V. Zavalishin, "The Art of VA Filter Design", which stay
// stable while they move. The chain is twelve stages long whatever the
// switch, which picks where to take it from, so that a switch crossfades
// between two taps.
type phaser struct {
	lfo                          lfo
	depth, center, feedback, wet dsp.Smooth
	stages                       crossfade
	chain                        [12]dsp.Allpass
	block                        dsp.DCBlocker
	last                         float32
}

func newPhaser() *phaser {
	return &phaser{lfo: newLFO(0.5), depth: dsp.Smooth{Value: 0.7}, center: dsp.Smooth{Value: dsp.Log2(800)},
		wet: dsp.Smooth{Value: 0.5}, stages: newCrossfade(1)}
}

func (ph *phaser) Process(x, p []float32, c *Context) {
	hz := sweepTarget(p[0], p[1], c)
	center := dsp.Log2(p[3])
	ph.stages.set(p[5])
	for i := range x {
		phase := ph.lfo.next(hz)
		// a full sweep spans three octaves each way
		octave := ph.center.Next(center) + 3*ph.depth.Next(p[2]/100)*dsp.Sine(phase)
		g := dsp.AllpassGain(min(dsp.Exp2(octave), 20000))
		y := x[i] + ph.feedback.Next(p[4]/100)*dsp.Tanh(ph.block.Process(ph.last))
		from, to := float32(0), float32(0)
		for s := range ph.chain {
			y = ph.chain[s].Process(y, g)
			if s+1 == 2*(ph.stages.from+1) {
				from = y
			}
			if s+1 == 2*(ph.stages.to+1) {
				to = y
			}
		}
		ph.last = from + ph.stages.next()*(to-from)
		// the notches take some 2 dB away, given back
		x[i] = blend(x[i], ph.last, ph.wet.Next(p[6]/100)) * 1.25
	}
}
