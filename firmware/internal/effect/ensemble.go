package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "ensemble", Title: "String Ensemble", Group: "modulation",
		About: "The lush choir of a string machine",
		New:   func() Block { return wide(newEnsemble()) },
		Parameters: []Parameter{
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
// delays are a third of a turn apart, each swept by a slow and a fast oscillator at
// once, with hardly anything dry.
type ensemble struct {
	oscillator oscillator
	fast       signal.Oscillator
	knobs      eased
	sides      [2]struct {
		line *signal.Delay
		at   [3]slide
		near slide
		low  signal.OnePole
		mix  mixer
	}
}

func newEnsemble() *ensemble {
	ensemble := &ensemble{oscillator: newOscillator(0.6)}
	for s := range ensemble.sides {
		ensemble.sides[s].line = signal.NewDelay(Rate / 40)
	}
	return ensemble
}

func (e *ensemble) ProcessStereo(left, right, knobs []float32, context *Context) {
	frequency := sweepTarget(knobs[0], knobs[1], context)
	for len(left) > 0 {
		count := min(len(left), span)
		phase, smoothed := e.oscillator.span(frequency, count), e.knobs.span(knobs)
		fast := e.fast.Next(smoothed[3] * float32(count))
		slowly, quickly := 0.0035*Rate*smoothed[2]/100, 0.0012*Rate*smoothed[4]/100
		dry, wet := equal(smoothed[7] / 100)
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &e.sides[s]
			for i := range side.at {
				at := float32(i)/3 + float32(s)*smoothed[6]/200
				side.at[i].to(0.0042*Rate*(1+float32(s)*smoothed[6]/150)+slowly*signal.Sine(phase+at)+quickly*signal.Sine(fast+at), count)
			}
			at := float32(s) * smoothed[6] / 200
			side.near.to(0.75+0.25*smoothed[2]/100*signal.Sine(phase+at)+0.35*smoothed[4]/100*signal.Sine(fast+at), count)
			side.low.Tune(smoothed[5])
			side.mix.to(dry, wet, count)
			for i, value := range samples {
				side.line.Write(value)
				var output float32
				for j := range side.at {
					output += side.line.Read(side.at[j].next())
				}
				output, _ = side.low.Process(output * side.near.next())
				samples[i] = side.mix.next(value, output)
			}
		}
		left, right = left[count:], right[count:]
	}
}
