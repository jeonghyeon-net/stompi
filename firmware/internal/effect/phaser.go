package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "phaser", Title: "Phaser", Group: "modulation",
		About: "A slow, chewy swirl",
		New:   func() Block { return wide(newPhaser()) },
		Params: []Param{
			sweepRate(0.02, 10, 0.4),
			sweepSync,
			percentKnob("depth", "Depth", 0, 65),
			{Name: "center", Title: "Center", Unit: "Hz", Min: 100, Max: 5000, Default: 800, Log: true},
			{Name: "feedback", Title: "Feedback", Unit: "%", Min: -90, Max: 90, Default: 70},
			switchKnob("stages", "Stages", 1, "2", "4", "6", "8", "10", "12"),
			spreadKnob(25),
			{Name: "mix", Title: "Mix", Unit: "%", Max: 50, Default: 50}, // more has shallower notches again
		}})
}

// phaser mixes the sound with itself through a chain of allpass filters,
// whose frequency an LFO sweeps in octaves: where the chain turns the phase
// by half a turn the two cancel, a notch for every two stages. The filters
// are those of V. Zavalishin, "The Art of VA Filter Design", which stay
// stable while they move. The switch picks where to take the sound from the
// chain, and crossfades between two taps.
type phaser struct {
	lfo    lfo
	knobs  eased
	stages crossfade
	sides  [2]struct {
		gain  slide
		fb    slide
		mix   mixer
		chain [12]signal.Allpass
		block signal.OffsetBlocker
		last  float32
	}
}

func newPhaser() *phaser { return &phaser{lfo: newLFO(0.4), stages: newCrossfade(1)} }

func (ph *phaser) ProcessStereo(l, r, p []float32, c *Context) {
	hz := sweepTarget(p[0], p[1], c)
	for len(l) > 0 {
		n := min(len(l), span)
		phase, k := ph.lfo.span(hz, n), ph.knobs.span(p)
		ph.stages.set(p[5])
		fade := ph.stages.t
		from, to := 2*ph.stages.from+1, 2*ph.stages.to+1
		center, fb := signal.Log2(k[3]), k[4]/100
		// the notches take some 2 dB away, given back
		mix := k[7] / 100
		level := 1 + 2*mix*(0.4-0.3*max(fb, -fb))
		for s, x := range [2][]float32{l[:n], r[:n]} {
			side := &ph.sides[s]
			ph.stages.t = fade
			// a full sweep spans three octaves each way
			octave := center + float32(s)*k[6]/80 + 3*k[2]/100*signal.Sine(phase+float32(s)*k[6]/200)
			side.gain.to(signal.AllpassGain(min(signal.Exp2(octave), 20000)), n)
			side.fb.to(fb, n)
			side.mix.to(level*(1-mix), level*mix, n)
			chain := side.chain[:max(from, to)+1]
			for i, v := range x {
				g := side.gain.next()
				y := v + side.fb.next()*signal.Tanh(side.block.Process(side.last))
				var a, b float32
				for j := range chain {
					y = chain[j].Process(y, g)
					if j == from {
						a = y
					}
					if j == to {
						b = y
					}
				}
				side.last = blend(a, b, ph.stages.next())
				x[i] = side.mix.next(v, side.last)
			}
		}
		l, r = l[n:], r[n:]
	}
}
