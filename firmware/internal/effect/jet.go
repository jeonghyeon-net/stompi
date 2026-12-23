package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "jet", Title: "Tape Flanger", Group: "modulation",
		About: "Two tapes that swallow the sound as they pass",
		New:   func() Block { return wide(newJet()) },
		Parameters: []Parameter{
			sweepRate(0.02, 5, 0.5),
			sweepSync,
			percentKnob("depth", "Depth", 0, 60),
			{Name: "offset", Title: "Offset", Unit: "%", Min: 0, Max: 100, Default: 1},
			switchKnob("polarity", "Polarity", 1, "plus", "minus"),
			toneKnob(14000),
			spreadKnob(10),
			percentKnob("mix", "Mix", 0, 95),
		}})
}

// jet plays the sound from two tapes, and holds one back, then the other: as
// they pass each other the comb opens up through the highest notes and closes
// again, which no delay against the dry sound can do. With minus they cancel
// there, and only the deepest lows stay; the less they sway the farther apart they rest,
// or they would swallow the guitar for good. The tape that leads is never late,
// so neither is the playing.
type jet struct {
	oscillator oscillator
	knobs      eased
	sides      [2]struct {
		line  *signal.Delay
		split signal.OnePole
		at    [2]slide
		low   [2]signal.OnePole // of the tape that leads, which is brighter, and the other
		mix   mixer
	}
}

func newJet() *jet {
	jet := &jet{oscillator: newOscillator(0.5)}
	for s := range jet.sides {
		jet.sides[s].line = signal.NewDelay(Rate / 50)
		jet.sides[s].split.Tune(40)
	}
	return jet
}

func (j *jet) ProcessStereo(left, right, knobs []float32, context *Context) {
	frequency := sweepTarget(knobs[0], knobs[1], context)
	for len(left) > 0 {
		count := min(len(left), span)
		phase, smoothed := j.oscillator.span(frequency, count), j.knobs.span(knobs)
		// no more than some 80 cents, however fast
		swing := min(0.0035*Rate, 0.008*Rate/j.oscillator.frequency.Value) * smoothed[2] / 100
		mix := smoothed[7] / 100 * (1 - 2*smoothed[4])
		spread := smoothed[6] / 100
		// turned down it leaves the guitar alone: the tapes stand still, and the first is bright
		moving := min(smoothed[7]/25, 1)
		level := 1 / float32(math.Sqrt(float64(1+mix*mix)))
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &j.sides[s]
			wave := signal.Sine(phase + 0.5*float32(s)*spread)
			// they pass each other slowly, and rest apart: together they would cancel for good
			rest := 0.00175 * Rate * (smoothed[3]/100 + 0.5*max(1-swing/(0.0019*Rate), 0))
			apart := moving * (swing*wave*max(wave, -wave) + rest + (0.5-float32(s))*0.002*Rate*spread*spread)
			// a round corner, where one takes over from the other
			first := 0.5 * (apart + float32(math.Sqrt(float64(apart*apart+4))))
			side.at[0].to(1+first, count)
			side.at[1].to(1+first-apart, count)
			side.low[0].Tune(2 * smoothed[5])
			side.low[1].Tune(smoothed[5])
			side.mix.to(level, level*mix, count)
			for i, v := range samples {
				low, high := side.split.Process(v)
				side.line.Write(high)
				tape := side.line.Read(side.at[0].next())
				a, _ := side.low[0].Process(tape)
				b, _ := side.low[1].Process(side.line.Read(side.at[1].next()))
				samples[i] = low + side.mix.next(blend(tape, a, moving), b)
			}
		}
		left, right = left[count:], right[count:]
	}
}
