package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "ensemble", Title: "String Ensemble", Group: "modulation",
		About: "The lush choir of a string machine",
		New:   func() Block { return wide(newEnsemble()) },
		Params: []Param{
			sweepRate(0.1, 3, 0.6),
			sweepSync,
			percentKnob("depth", "Depth", 0, 80),
			{Name: "fast", Title: "Shimmer rate", Unit: "Hz", Min: 3, Max: 12, Default: 6, Log: true},
			percentKnob("shimmer", "Shimmer", 0, 65),
			toneKnob(6000),
			spreadKnob(25),
			percentKnob("mix", "Mix", 0, 90),
		}})
}

// ensemble is the triple chorus of the old string machines: three copies whose
// delays are a third of a turn apart, each swept by a slow and a fast LFO at
// once, with hardly anything dry.
type ensemble struct {
	lfo   lfo
	fast  signal.Oscillator
	knobs eased
	sides [2]struct {
		line *signal.Delay
		at   [3]slide
		near slide
		low  signal.OnePole
		mix  mixer
	}
}

func newEnsemble() *ensemble {
	e := &ensemble{lfo: newLFO(0.6)}
	for s := range e.sides {
		e.sides[s].line = signal.NewDelay(Rate / 40)
	}
	return e
}

func (e *ensemble) ProcessStereo(l, r, p []float32, c *Context) {
	hz := sweepTarget(p[0], p[1], c)
	for len(l) > 0 {
		n := min(len(l), span)
		phase, k := e.lfo.span(hz, n), e.knobs.span(p)
		fast := e.fast.Next(k[3] * float32(n))
		slowly, quickly := 0.0035*Rate*k[2]/100, 0.0012*Rate*k[4]/100
		dry, wet := equal(k[7] / 100)
		for s, x := range [2][]float32{l[:n], r[:n]} {
			side := &e.sides[s]
			for i := range side.at {
				at := float32(i)/3 + float32(s)*k[6]/200
				side.at[i].to(0.0042*Rate*(1+float32(s)*k[6]/150)+slowly*signal.Sine(phase+at)+quickly*signal.Sine(fast+at), n)
			}
			at := float32(s) * k[6] / 200
			side.near.to(0.75+0.25*k[2]/100*signal.Sine(phase+at)+0.35*k[4]/100*signal.Sine(fast+at), n)
			side.low.Tune(k[5])
			side.mix.to(dry, wet, n)
			for i, v := range x {
				side.line.Write(v)
				var y float32
				for j := range side.at {
					y += side.line.Read(side.at[j].next())
				}
				y, _ = side.low.Process(y * side.near.next())
				x[i] = side.mix.next(v, y)
			}
		}
		l, r = l[n:], r[n:]
	}
}
