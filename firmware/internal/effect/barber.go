package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "barber", Title: "Endless Phaser", Group: "modulation",
		About: "A phaser that rises or falls forever",
		New:   func() Block { return wide(&barber{lfo: newLFO(0.3)}) },
		Params: []Param{
			sweepRate(0.02, 5, 0.3),
			sweepSync,
			switchKnob("direction", "Direction", 0, "up", "down", "apart"),
			percentKnob("depth", "Depth", 0, 100),
			percentKnob("resonance", "Resonance", 0, 75),
			{Name: "width", Title: "Width", Unit: "octaves", Min: 0.2, Max: 2, Default: 0.8, Log: true},
			spreadKnob(30),
		}})
}

// barber moves four notches and four peaks between them up without end, or
// down: each fades in at one end of the spectrum and out at the other, like
// the stripes of a barber's pole. After F. Esqueda, V. Välimäki and J. Parker,
// "Barberpole Phasing and Flanging Illusions", DAFx-15. Apart, the left goes
// up while the right goes down.
type barber struct {
	lfo   lfo
	knobs eased
	pole  [2]signal.Oscillator
	sides [2]struct {
		filters [8]signal.StateVariable
		gains   [8]slide
		level   slide
	}
}

func (b *barber) ProcessStereo(l, r, p []float32, c *Context) {
	hz := sweepTarget(p[0], p[1], c)
	for len(l) > 0 {
		n := min(len(l), span)
		k := b.knobs.span(p)
		b.lfo.span(hz, n)
		depth, peak := k[3]/100, k[4]/100
		q := 1.4 / k[5]
		for s, x := range [2][]float32{l[:n], r[:n]} {
			side := &b.sides[s]
			// a period moves each notch to the next, a quarter of the way
			way := b.lfo.hz.Value * float32(n) / 4
			if d := choice(p[2], 3); d == 1 || d == 2 && s == 1 {
				way = -way
			}
			o := &b.pole[s]
			if o.Next(way) < 0 {
				o.Phase++
			}
			for i := range side.filters {
				at := o.Phase + float32(i)/8 + float32(s)*k[6]/800
				at -= float32(int(at))
				f := &side.filters[i]
				f.Tune(60*signal.Exp2(8*at), q)
				g := 0.5 - 0.5*signal.Sine(at+0.25)
				if i%2 == 0 {
					g *= -depth
				} else {
					g *= depth * 5 * peak
				}
				side.gains[i].to(g/q, n)
			}
			side.level.to(1/(1+0.95*depth*peak), n)
			for i, v := range x {
				for j := range side.filters {
					_, band, _ := side.filters[j].Process(v)
					v += band * side.gains[j].next()
				}
				x[i] = v * side.level.next()
			}
		}
		l, r = l[n:], r[n:]
	}
}
