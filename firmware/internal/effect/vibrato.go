package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "vibrato", Title: "Vibrato", Group: "modulation",
		About: "Pitch that bends up and down",
		New:   func() Block { return wide(newVibrato()) },
		Params: []Param{
			sweepRate(0.1, 12, 5.5),
			sweepSync,
			percentKnob("depth", "Depth", 0, 35),
			percentKnob("throb", "Throb", 0, 50),
			toneKnob(6000),
			spreadKnob(15),
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// vibrato bends the pitch up and down by reading the sound from a delay that
// an LFO sweeps, as a chorus does with nothing dry. Depth 100% is two
// semitones each way at any rate. Throb makes the flat side darker and
// quieter, as the slower clock of a bucket brigade and a hand on a string do.
type vibrato struct {
	lfo   lfo
	knobs eased
	swing creep // of the delay, in frames
	sides [2]struct {
		line            *signal.Delay
		low             signal.Allpass
		at, tone, level slide
		mix             mixer
	}
}

func newVibrato() *vibrato {
	v := &vibrato{lfo: newLFO(5.5)}
	for s := range v.sides {
		v.sides[s].line = signal.NewDelay(Rate / 20)
	}
	return v
}

// semitone is how far a semitone is from 1, as a ratio of frequencies.
const semitone = 0.05946

func (v *vibrato) ProcessStereo(l, r, p []float32, c *Context) {
	hz := sweepTarget(p[0], p[1], c)
	for len(l) > 0 {
		n := min(len(l), span)
		phase, k := v.lfo.span(hz, n), v.knobs.span(p)
		// the pitch moves by 2π f A of the delay's swing A in seconds
		swing := v.swing.span(1 + min(p[2]/100*2*semitone/(6.2831853*v.lfo.hz.Value), 0.02)*Rate)
		throb := k[3] / 100 * min(k[2]/30, 1)
		for s, x := range [2][]float32{l[:n], r[:n]} {
			side := &v.sides[s]
			at := phase + float32(s)*k[5]/200
			side.at.to(1+swing*(1+signal.Sine(at)), n)
			// the pitch is a quarter of a turn from the delay
			flat := 0.5 + 0.5*signal.Sine(at+0.25)
			side.tone.to(signal.AllpassGain(k[4]*signal.Exp2(-3.5*throb*flat)), n)
			side.level.to(1+throb*(0.9-0.9*flat), n)
			side.mix.to(1-k[6]/100, k[6]/100, n)
			for i, dry := range x {
				side.line.Write(dry)
				y := side.line.Read(side.at.next())
				// half of a sound and its allpass is its low pass
				y = 0.5 * (y + side.low.Process(y, side.tone.next())) * side.level.next()
				x[i] = side.mix.next(dry, y)
			}
		}
		l, r = l[n:], r[n:]
	}
}
