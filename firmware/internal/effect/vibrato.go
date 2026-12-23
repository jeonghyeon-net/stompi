package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "vibrato", Title: "Vibrato", Group: "modulation",
		About: "The whole note bends up and down, and throbs",
		New:   func() Block { return wide(newVibrato()) },
		Parameters: []Parameter{
			sweepRate(0.1, 12, 5.5),
			sweepSync,
			percentKnob("depth", "Depth", 0, 70),
			percentKnob("throb", "Throb", 0, 75),
			toneKnob(9000),
			spreadKnob(0),
			percentKnob("mix", "Mix", 0, 100),
			{Name: "wait", Title: "Wait", Unit: "ms", Max: 800},
			percentKnob("human", "Human", 0, 0),
		}})
}

// vibrato bends the pitch up and down by reading the sound from a delay that
// a slow oscillator sweeps, as a chorus does with nothing dry. Depth 100% is two
// semitones each way at any rate. Throb makes the flat side darker and
// quieter, as the slower clock of a bucket brigade and a hand on a string do. With a
// wait each note is straight when it is picked and begins to sway when it is held, as a
// singer's does; human makes no two turns alike. The more the sides are apart, the more
// each also hears a second voice that sways the other way.
type vibrato struct {
	oscillator oscillator
	knobs      eased
	swing      creep // of the delay, in frames
	strokes    strokes
	onsets     int
	held       float32    // milliseconds since the last stroke
	grown      [2]float32 // how much of the depth a held note has, eased
	dice       dice
	loose      [2][2]float32 // how far the rate and the depth are off just now
	sides      [2]struct {
		line            *signal.Delay
		low             signal.Allpass
		at, tone, level slide
		other, second   slide // where the second voice is, and how loud
		mix             mixer
	}
}

func newVibrato() *vibrato {
	vibrato := &vibrato{oscillator: newOscillator(5.5), strokes: newStrokes(), grown: [2]float32{1, 1}}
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
		smoothed := v.knobs.span(knobs)
		sway, human := v.hold(left[:count], right[:count], knobs[7]), smoothed[8]/100
		for i := range v.loose {
			v.loose[i][0] += 0.004 * (v.dice.next() - v.loose[i][0])
			v.loose[i][1] += 0.004 * (v.loose[i][0] - v.loose[i][1])
		}
		phase := v.oscillator.span(frequency*(1+14*human*v.loose[0][1]), count)
		sway *= max(1+24*human*v.loose[1][1], 0)
		depth := knobs[2] / 100
		// the pitch moves by 2π f A of the delay's swing A in seconds
		swing := v.swing.span(1 + min((depth+beyond(depth, 0.3))*semitone/(6.2831853*v.oscillator.frequency.Value), 0.02)*Rate)
		swing = min(1+sway*(swing-1), 0.0225*Rate)
		throb := smoothed[3] / 100 * min(smoothed[2]/30, 1) * min(sway, 1)
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &v.sides[s]
			at := phase + float32(s)*smoothed[5]/200
			side.at.to(3+swing*(1+signal.Sine(at)), count)
			apart := smoothed[5] / 100
			side.other.to(3+swing*(1-signal.Sine(at)), count)
			side.second.to(0.5*apart, count)
			// the pitch is a quarter of a turn from the delay
			flat := 0.5 + 0.5*signal.Sine(at+0.25)
			side.tone.to(signal.AllpassGain(smoothed[4]*signal.Exp2(-4.5*throb*flat)), count)
			side.level.to(1+throb*(0.7-1.2*flat), count)
			side.mix.to(1-smoothed[6]/100, smoothed[6]/100, count)
			for i, dry := range samples {
				side.line.Write(dry)
				second := side.second.next()
				y := (1 - second) * side.line.ReadClean(side.at.next())
				if second > 0 {
					y += second * side.line.ReadClean(side.other.next())
				}
				// half of a sound and its allpass is its low pass
				y = 0.5 * (y + side.low.Process(y, side.tone.next())) * side.level.next()
				samples[i] = side.mix.next(dry, y)
			}
		}
		left, right = left[count:], right[count:]
	}
}

// hold returns how much a note sways that has been held for a while.
func (v *vibrato) hold(left, right []float32, wait float32) float32 {
	grown := float32(1)
	if wait > 0 {
		for i, sample := range left {
			v.strokes.next(0.5 * (sample + right[i]))
		}
		v.held += 1000 * float32(len(left)) / Rate
		if v.onsets != v.strokes.onsets {
			v.onsets, v.held = v.strokes.onsets, 0
		}
		grown = curve(min(max((v.held-wait)/(100+wait), 0), 1))
	}
	pace := settle(1.0/(0.03*Rate), len(left))
	v.grown[0] += pace * (grown - v.grown[0])
	v.grown[1] += pace * (v.grown[0] - v.grown[1])
	return v.grown[1]
}
