package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "ensemble", Title: "String Ensemble", Group: "modulation",
		About: "Your guitar, bowed and shivering like a string machine",
		New:   func() Block { return wide(newEnsemble()) },
		Parameters: []Parameter{
			sweepRate(0.1, 6, 0.6),
			sweepSync,
			percentKnob("depth", "Depth", 0, 60),
			{Name: "fast", Title: "Shimmer rate", Unit: "Hz", Min: 2, Max: 18, Default: 6.5, Log: true},
			percentKnob("shimmer", "Shimmer", 0, 65),
			toneKnob(9000),
			spreadKnob(100),
			percentKnob("mix", "Mix", 0, 95),
		}})
}

// ensemble is the triple chorus of the old string machines: three copies whose
// delays are a third of a turn apart, each swept by a slow and a fast oscillator at
// once. As a string machine knows no pick, each stroke swells up as if it were bowed, and
// what fades is held up for a while; what sounds on, as after a drive, stays as loud as it
// is. The lowest notes do not sway.
type ensemble struct {
	oscillator oscillator
	fast       signal.Oscillator
	knobs      eased
	swing      creep              // of the slow one, in frames
	bow        [2]signal.Envelope // quick and slow
	shiver     slide
	even       *steadier
	sides      [2]struct {
		line  *signal.Delay
		at    [3]slide
		split signal.OnePole
		low   signal.OnePole
		silk  signal.OnePole
		mix   mixer
	}
}

func newEnsemble() *ensemble {
	ensemble := &ensemble{oscillator: newOscillator(0.6), even: newSteadier(0, 1.4)}
	for s := range ensemble.sides {
		ensemble.sides[s].line = signal.NewDelay(Rate / 25)
		ensemble.sides[s].split.Tune(220)
		ensemble.sides[s].silk.Tune(2500)
	}
	ensemble.shiver.now = 1
	ensemble.bow[0].Times(0.001, 0.06)
	ensemble.bow[1].Times(0.1, 3)
	return ensemble
}

func (e *ensemble) ProcessStereo(left, right, knobs []float32, context *Context) {
	frequency := sweepTarget(knobs[0], knobs[1], context)
	for len(left) > 0 {
		count := min(len(left), span)
		in := power(left[:count], right[:count])
		phase, smoothed := e.oscillator.span(frequency, count), e.knobs.span(knobs)
		fast := e.fast.Next(smoothed[3] * float32(count))
		depth, shimmer, spread := knobs[2]/100, smoothed[4]/100, smoothed[6]/100
		slowly := e.swing.span(1 + 0.003*Rate*depth*(0.3+1.95*depth*depth)*max(0.45, min(1, 0.6/e.oscillator.frequency.Value)))
		quickly := 0.0005 * Rate * shimmer * (1.5 + 0.4*shimmer)
		delay := max(0.0042*Rate, slowly+quickly+4)
		dry, wet := equal(smoothed[7] / 100)
		var bowed [span]float32
		// the hand on the bow shivers, too
		e.shiver.to(1+0.35*shimmer*signal.Sine(fast), count)
		for i, v := range left[:count] {
			loud := max(v, -v, right[i], -right[i])
			quick, slow := e.bow[0].Next(loud), e.bow[1].Next(loud)
			bowed[i] = min(1.2*(slow+1e-5)/(quick+1e-5), 3.5, 1+1500*quick) * e.shiver.next() // but not the noise
		}
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &e.sides[s]
			for i := range side.at {
				at := float32(i)/3 + 0.5*float32(s)*spread
				side.at[i].to(delay*(1+float32(s)*spread/1.5+0.4*spread*float32(i))+slowly*signal.Sine(phase+at)+quickly*signal.Sine(fast+at), count)
			}
			side.low.Tune(smoothed[5])
			// close together they add up to more
			side.mix.to(dry, wet*(0.8+0.2*spread), count)
			// copies are quicker
			line, at, split, tone, mix := side.line, side.at, side.split, side.low, side.mix
			for i, value := range samples {
				low, high := split.Process(value)
				line.Write(high)
				output, _ := tone.Process(0.65 * (line.Read(at[0].next()) + line.Read(at[1].next()) + line.Read(at[2].next())))
				_, silk := side.silk.Process(output)
				output += silk
				samples[i] = 0.35*low*bowed[i] + mix.next(high, output*bowed[i])
			}
			side.at, side.split, side.low, side.mix = at, split, tone, mix
		}
		e.even.play(in, left[:count], right[:count])
		left, right = left[count:], right[count:]
	}
}
