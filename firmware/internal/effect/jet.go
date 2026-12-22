package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "jet", Title: "Tape Flanger", Group: "modulation",
		About: "Two tapes passing through each other",
		New:   func() Block { return wide(newJet()) },
		Params: []Param{
			sweepRate(0.02, 5, 0.2),
			sweepSync,
			percentKnob("depth", "Depth", 0, 60),
			{Name: "offset", Title: "Offset", Unit: "%", Min: 0, Max: 100, Default: 10},
			switchKnob("polarity", "Polarity", 1, "plus", "minus"),
			toneKnob(12000),
			spreadKnob(15),
			percentKnob("mix", "Mix", 0, 95),
		}})
}

// jet plays the sound from two tapes, and holds one back, then the other: as
// they pass each other the comb opens up through the highest notes and closes
// again, which no delay against the dry sound can do. With minus they cancel
// there. The tape that leads is never late, so neither is the playing.
type jet struct {
	lfo   lfo
	knobs eased
	sides [2]struct {
		line *signal.Delay
		at   [2]slide
		low  signal.OnePole
		mix  mixer
	}
}

func newJet() *jet {
	j := &jet{lfo: newLFO(0.2)}
	for s := range j.sides {
		j.sides[s].line = signal.NewDelay(Rate / 50)
	}
	return j
}

func (j *jet) ProcessStereo(l, r, p []float32, c *Context) {
	hz := sweepTarget(p[0], p[1], c)
	for len(l) > 0 {
		n := min(len(l), span)
		phase, k := j.lfo.span(hz, n), j.knobs.span(p)
		mix := k[7] / 100 * (1 - 2*k[4])
		for s, x := range [2][]float32{l[:n], r[:n]} {
			side := &j.sides[s]
			wave := signal.Sine(phase + float32(s)*k[6]/200)
			// they pass each other slowly
			apart := 0.0035 * Rate * (k[2]/100*wave*max(wave, -wave) + 0.5*k[3]/100)
			// a round corner, where one takes over from the other
			first := 0.5 * (apart + float32(math.Sqrt(float64(apart*apart+4))))
			side.at[0].to(1+first, n)
			side.at[1].to(1+first-apart, n)
			side.low.Tune(k[5])
			side.mix.to(0.9, 0.9*mix, n)
			for i, v := range x {
				side.line.Write(v)
				a := side.line.Read(side.at[0].next())
				b, _ := side.low.Process(side.line.Read(side.at[1].next()))
				x[i] = side.mix.next(a, b)
			}
		}
		l, r = l[n:], r[n:]
	}
}
