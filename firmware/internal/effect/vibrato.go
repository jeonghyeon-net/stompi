package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "vibrato", Title: "Vibrato", Group: "modulation",
		About: "Pitch that bends up and down",
		New:   func() Block { return wide(newVibrato()) },
		Parameters: []Parameter{
			sweepRate(0.1, 12, 5.5),
			sweepSync,
			percentKnob("depth", "Depth", 0, 30),
			percentKnob("throb", "Throb", 0, 25),
			toneKnob(9000),
			spreadKnob(0),
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// vibrato bends the pitch up and down by reading the sound from a delay that
// a slow oscillator sweeps, as a chorus does with nothing dry. Depth 100% is two
// semitones each way at any rate. Throb makes the flat side darker and
// quieter, as the slower clock of a bucket brigade and a hand on a string do.
type vibrato struct {
	oscillator oscillator
	knobs      eased
	swing      creep // of the delay, in frames
	sides      [2]struct {
		line            *signal.Delay
		low             signal.Allpass
		at, tone, level slide
		mix             mixer
	}
}

func newVibrato() *vibrato {
	vibrato := &vibrato{oscillator: newOscillator(5.5)}
	for s := range vibrato.sides {
		vibrato.sides[s].line = signal.NewDelay(Rate / 20)
	}
	return vibrato
}

// semitone is how far a semitone is from 1, as a ratio of frequencies.
const semitone = 0.05946

func (v *vibrato) ProcessStereo(left, right, knobs []float32, context *Context) {
	frequency := sweepTarget(knobs[0], knobs[1], context)
	for len(left) > 0 {
		count := min(len(left), span)
		phase, smoothed := v.oscillator.span(frequency, count), v.knobs.span(knobs)
		depth := knobs[2] / 100
		// the pitch moves by 2π f A of the delay's swing A in seconds
		swing := v.swing.span(1 + min((depth+beyond(depth, 0.3))*semitone/(6.2831853*v.oscillator.frequency.Value), 0.02)*Rate)
		throb := smoothed[3] / 100 * min(smoothed[2]/30, 1)
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &v.sides[s]
			at := phase + float32(s)*smoothed[5]/200
			side.at.to(1+swing*(1+signal.Sine(at)), count)
			// the pitch is a quarter of a turn from the delay
			flat := 0.5 + 0.5*signal.Sine(at+0.25)
			side.tone.to(signal.AllpassGain(smoothed[4]*signal.Exp2(-3.5*throb*flat)), count)
			side.level.to(1+throb*(0.5-0.9*flat), count)
			side.mix.to(1-smoothed[6]/100, smoothed[6]/100, count)
			for i, dry := range samples {
				side.line.Write(dry)
				y := side.line.Read(side.at.next())
				// half of a sound and its allpass is its low pass
				y = 0.5 * (y + side.low.Process(y, side.tone.next())) * side.level.next()
				samples[i] = side.mix.next(dry, y)
			}
		}
		left, right = left[count:], right[count:]
	}
}
