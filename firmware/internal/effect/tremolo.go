package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "tremolo", Title: "Tremolo", Group: "modulation",
		About: "Volume that pulses, soft or square",
		New:   func() Block { return wide(newTremolo()) },
		Params: []Param{
			sweepRate(0.2, 20, 5),
			sweepSync,
			percentKnob("depth", "Depth", 0, 85),
			switchKnob("mode", "Mode", 0, "classic", "harmonic", "optical", "square", "rise", "fall"),
			halfKnob,
			spreadKnob(0),
		}})
	register(&Kind{Name: "harmonic", Title: "Harmonic Tremolo", Group: "modulation",
		About: "Lows and highs take turns, soft and swirling",
		New:   func() Block { return wide(&harmonic{lfo: newLFO(3.5)}) },
		Params: []Param{
			sweepRate(0.2, 20, 3.5),
			sweepSync,
			percentKnob("depth", "Depth", 0, 90),
			{Name: "split", Title: "Split", Unit: "Hz", Min: 150, Max: 3000, Default: 600, Log: true},
			halfKnob,
			{Name: "balance", Title: "Low / high", Unit: "%", Min: -100, Max: 100},
			spreadKnob(25),
		}})
}

// tremolo turns the level up and down. Classic squashes a sine a little, as a
// valve's bias does; harmonic turns the lows and the highs in turns; opto
// drives a lamp and a photo resistor; square chops; rise and fall swell and
// strike. The width is how much of a period the first half takes. The edges
// are rounded off in about 3 ms.
type tremolo struct {
	lfo   lfo
	knobs eased
	sides [2]struct {
		lamp   lamp
		edge   [2][2]float32
		halves halves
	}
}

func newTremolo() *tremolo { return &tremolo{lfo: newLFO(5)} }

func (t *tremolo) ProcessStereo(l, r, p []float32, c *Context) {
	hz := sweepTarget(p[0], p[1], c)
	for len(l) > 0 {
		n := min(len(l), span)
		phase, k := t.lfo.span(hz, n), t.knobs.span(p)
		for s, x := range [2][]float32{l[:n], r[:n]} {
			side := &t.sides[s]
			at := bent(phase+float32(s)*k[5]/200, k[4]/100)
			wave := signal.Sine(at)
			light := side.lamp.next(0.5+0.5*wave, t.lfo.hz.Value*float32(n))
			low := squash(wave)
			high := low
			switch choice(p[3], 6) {
			case 1:
				high = -low
			case 2:
				low = 2*light*light - 1
				high = low
			case 3:
				low = 1
				if at >= 0.5 {
					low = -1
				}
				high = low
			case 4:
				low = 2*at - 1
				high = low
			case 5:
				low = 1 - 2*at
				high = low
			}
			for j, m := range [2]float32{low, high} {
				e := &side.edge[j]
				e[0] += 0.2 * (m - e[0])
				e[1] += 0.2 * (e[0] - e[1])
				side.halves.gain[j].to((1+0.003*k[2])*swell(e[1], k[2]/100), n)
			}
			side.halves.process(x, 800)
		}
		l, r = l[n:], r[n:]
	}
}

// halves turns the lows and the highs of a side.
type halves struct {
	split signal.StateVariable
	gain  [2]slide
}

func (b *halves) process(x []float32, hz float32) {
	// Q 0.5: the low pass less the high pass is an allpass, so the bands sum flat
	b.split.Tune(hz, 0.5)
	for i, v := range x {
		low, _, high := b.split.Process(v)
		x[i] = low*b.gain[0].next() - high*b.gain[1].next()
	}
}

// squash bends a sine towards a square, as tanh(s) / tanh(1).
func squash(s float32) float32 { return signal.Tanh(s) * 1.31304 }

// swell is the level at m from -1 to 1: 1 at the top and 1 - depth at the
// bottom.
func swell(m, depth float32) float32 { return 1 - depth*(1-m)*0.5 }

// harmonic turns the lows up while it turns the highs down, and back, as old
// valve amps did: it sways between dark and bright.
type harmonic struct {
	lfo   lfo
	knobs eased
	sides [2]halves
}

func (h *harmonic) ProcessStereo(l, r, p []float32, c *Context) {
	hz := sweepTarget(p[0], p[1], c)
	for len(l) > 0 {
		n := min(len(l), span)
		phase, k := h.lfo.span(hz, n), h.knobs.span(p)
		balance := k[5] / 100
		for s, x := range [2][]float32{l[:n], r[:n]} {
			wave := squash(signal.Sine(bent(phase+float32(s)*k[6]/200, k[4]/100)))
			b := &h.sides[s]
			b.gain[0].to((1+0.004*k[2])*swell(wave, k[2]/100)*min(1, 1-balance), n)
			b.gain[1].to((1+0.004*k[2])*swell(-wave, k[2]/100)*min(1, 1+balance), n)
			b.process(x, k[3])
		}
		l, r = l[n:], r[n:]
	}
}
