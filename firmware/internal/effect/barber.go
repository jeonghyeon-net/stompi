package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "barber", Title: "Endless Phaser", Group: "modulation",
		About: "A phaser that rises or falls forever",
		New:   func() Block { return wide(&barber{oscillator: newOscillator(0.3)}) },
		Parameters: []Parameter{
			sweepRate(0.02, 5, 0.3),
			sweepSync,
			switchKnob("direction", "Direction", 0, "up", "down", "apart"),
			percentKnob("depth", "Depth", 0, 75),
			percentKnob("resonance", "Resonance", 0, 40),
			{Name: "width", Title: "Width", Unit: "octaves", Min: 0.1, Max: 4, Default: 0.8, Log: true},
			spreadKnob(30),
		}})
}

// barber moves four notches and four peaks between them up without end, or
// down: each fades in at one end of the spectrum and out at the other, like
// the stripes of a barber's pole. After F. Esqueda, V. Välimäki and J. Parker,
// "Barberpole Phasing and Flanging Illusions", DAFx-15. Apart, the left goes
// up while the right goes down.
type barber struct {
	oscillator oscillator
	knobs      eased
	distance   distance
	pole       [2]signal.Oscillator
	sides      [2]struct {
		filters [8]signal.StateVariable
		gains   [8]slide
		level   slide
	}
}

func (b *barber) ProcessStereo(left, right, knobs []float32, context *Context) {
	frequency := sweepTarget(knobs[0], knobs[1], context)
	for len(left) > 0 {
		count := min(len(left), span)
		smoothed := b.knobs.span(knobs)
		b.oscillator.span(frequency, count)
		depth, peak := smoothed[3]/100, smoothed[4]/100
		quality := 1.4 / smoothed[5]
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &b.sides[s]
			// a period moves each notch to the next, a quarter of the way
			way := b.oscillator.frequency.Value * float32(count) / 4
			if d := choice(knobs[2], 3); d == 1 || d == 2 && s == 1 {
				way = -way
			}
			oscillator := &b.pole[s]
			if oscillator.Next(way) < 0 {
				oscillator.Phase++
			}
			for i := range side.filters {
				at := oscillator.Phase + float32(i)/8 + float32(s)*smoothed[6]/800
				at -= float32(int(at))
				filter := &side.filters[i]
				filter.Tune(60*signal.Exp2(8*at), quality)
				gain := 0.5 - 0.5*signal.Sine(at+0.25)
				if i%2 == 0 {
					gain *= -depth
				} else {
					gain *= depth * 5 * peak
				}
				side.gains[i].to(gain/quality, count)
			}
			side.level.to(1/(1+1.1*depth*peak), count)
			for i, value := range samples {
				for j := range side.filters {
					_, band, _ := side.filters[j].Process(value)
					value += band * side.gains[j].next()
				}
				samples[i] = value * side.level.next()
			}
		}
		b.distance.process(left[:count], right[:count], beyond(smoothed[6]/100, 0.3))
		left, right = left[count:], right[count:]
	}
}
