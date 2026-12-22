package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "singing-vibrato", Title: "Singing Vibrato", Group: "modulation",
		About: "Held notes begin to sway, as a singer's do",
		New:   func() Block { return wide(newSingingVibrato()) },
		Parameters: []Parameter{
			{Name: "rate", Title: "Rate", Unit: "Hz", Min: 2, Max: 10, Default: 5.6, Log: true},
			percentKnob("depth", "Depth", 0, 50),
			timeKnob("wait", "Wait", 10, 2000, 120),
			timeKnob("rise", "Rise", 20, 3000, 300),
			percentKnob("breath", "Breath", 0, 40),
			percentKnob("human", "Human", 0, 35),
		}})
}

// singingVibrato leaves each note straight as it is picked, and lets it sway only
// when it is held, slowly at first and then a little faster. Breath makes the
// voice swell and brighten with the sway, as a throat does; human makes no two
// turns alike. Singers sway 5 to 7 times a second by some 50 to 100 cents each
// way: "The Science of the Singing Voice" (1987).
type singingVibrato struct {
	oscillator signal.Oscillator
	knobs      eased
	picks      picks
	onsets     int
	held       float32 // seconds since the last pick
	depth      [2]float32
	dice       dice
	loose      [2][2]float32 // how far the rate and the depth are off just now
	sides      [2]struct {
		line            *signal.Delay
		low             signal.Allpass
		at, tone, level slide
	}
}

func newSingingVibrato() *singingVibrato {
	vibrato := &singingVibrato{}
	for s := range vibrato.sides {
		vibrato.sides[s].line = signal.NewDelay(Rate / 20)
	}
	return vibrato
}

func (v *singingVibrato) ProcessStereo(left, right, knobs []float32, _ *Context) {
	for len(left) > 0 {
		count := min(len(left), span)
		smoothed := v.knobs.span(knobs)
		for i, sample := range left[:count] {
			v.picks.next(0.5 * (sample + right[i]))
		}
		v.held += float32(count) / Rate
		if v.onsets != v.picks.onsets {
			v.onsets, v.held = v.picks.onsets, 0
		}
		for i := range v.loose {
			v.loose[i][0] += 0.004 * (v.dice.next() - v.loose[i][0])
			v.loose[i][1] += 0.004 * (v.loose[i][0] - v.loose[i][1])
		}
		human := smoothed[5] / 100
		grown := min(max((v.held-smoothed[2]/1000)/(smoothed[3]/1000), 0), 1)
		pace := settle(1.0/(0.06*Rate), count)
		v.depth[0] += pace * (curve(grown) - v.depth[0])
		v.depth[1] += pace * (v.depth[0] - v.depth[1])
		rate := smoothed[0] * (0.88 + 0.12*v.depth[1]) * (1 + 12*human*v.loose[0][1])
		phase := v.oscillator.Next(rate * float32(count))
		depth := v.depth[1] * (1 + 16*human*v.loose[1][1])
		part := smoothed[1] / 100
		// the pitch moves by 2π f A of the delay's swing A in seconds
		swing := max(depth*part*(0.5+part)*semitone/(6.2831853*rate)*Rate, 0)
		breath := smoothed[4] / 100 * depth
		sharp := signal.Sine(phase + 0.25)
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &v.sides[s]
			side.at.to(1+swing*(1-signal.Sine(phase)), count)
			side.level.to(1+0.8*breath*sharp, count)
			side.tone.to(signal.AllpassGain(14000*signal.Exp2(2.5*breath*(sharp-1))), count)
			for i, dry := range samples {
				side.line.Write(dry)
				y := side.line.Read(side.at.next())
				samples[i] = 0.5 * (y + side.low.Process(y, side.tone.next())) * side.level.next()
			}
		}
		left, right = left[count:], right[count:]
	}
}
