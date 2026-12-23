package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "slicer", Title: "Slicer", Group: "modulation",
		About: "Chops the sound into a rhythm",
		New:   func() Block { return wide(newSlicer()) },
		Parameters: []Parameter{
			{Name: "rate", Title: "Steps", Unit: "Hz", Min: 1, Max: 25, Default: 7, Log: true},
			{Name: "sync", Title: "Sync", Choices: Notes, Max: float32(len(Notes) - 1), Default: 0},
			switchKnob("pattern", "Pattern", 2, "every", "eighths", "gallop", "off beat", "3-3-2", "stutter", "broken", "half"),
			{Name: "length", Title: "Length", Unit: "%", Min: 10, Max: 100, Default: 55},
			percentKnob("depth", "Depth", 0, 100),
			percentKnob("swing", "Swing", 0, 0),
			{Name: "smooth", Title: "Smooth", Unit: "ms", Min: 2, Max: 80, Default: 4, Log: true},
			spreadKnob(0),
		}})
}

// rhythms are the steps of each pattern that sound, the first on the left.
var rhythms = [...]uint16{
	0b1111111111111111,
	0b1010101010101010,
	0b1011101110111011,
	0b0010001000100010,
	0b1001001010010010,
	0b1111000011101000,
	0b1101101001011001,
	0b1111111100000000,
}

// slicer opens and shuts a gate in a pattern of sixteen steps, at a step a
// note of the tempo. Swing lengthens every other step; spread lets the right
// side play what the left leaves out, and the highs of each fill its own gaps.
type slicer struct {
	oscillator oscillator
	knobs      eased
	steps      float32
	sides      [2]struct {
		edge [2]float32
		gain slide
		low  signal.OnePole
		thin slide // the highs that fill the gaps
	}
}

func newSlicer() *slicer {
	slicer := &slicer{oscillator: newOscillator(7)}
	for s := range slicer.sides {
		slicer.sides[s].low.Tune(1200)
	}
	return slicer
}

func (z *slicer) ProcessStereo(left, right, knobs []float32, context *Context) {
	frequency := sweepTarget(knobs[0], knobs[1], context)
	pattern := rhythms[choice(knobs[2], len(rhythms))]
	for len(left) > 0 {
		count := min(len(left), span)
		smoothed := z.knobs.span(knobs)
		z.oscillator.span(frequency, count)
		z.steps += z.oscillator.frequency.Value * float32(count) / Rate
		if z.steps >= 16 {
			z.steps -= 16
		}
		pair := int(z.steps) &^ 1
		step, at, size := pair, z.steps-float32(pair), 1+0.006*smoothed[5]
		if at >= size {
			step, at, size = pair+1, at-size, 2-size
		}
		open := float32(0)
		if pattern<<step&0x8000 != 0 && (at < size*smoothed[3]/100 || smoothed[3] > 99.5) {
			open = 1
		}
		edge := min(1, float32(count)/(smoothed[6]*0.5*Rate/1000))
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &z.sides[s]
			side.edge[0] += edge * (open + float32(s)*smoothed[7]/100*(1-2*open) - side.edge[0])
			side.edge[1] += edge * (side.edge[0] - side.edge[1])
			// what is left is louder, to make up for the rest
			depth := smoothed[4] / 100
			side.gain.to((1+0.3*depth)*(1-depth*(1-side.edge[1])), count)
			side.thin.to(0.007*smoothed[7]*depth*(1-side.edge[1]), count)
			if smoothed[7] < 0.01 {
				for i, v := range samples {
					samples[i] = v * side.gain.next()
				}
				continue
			}
			for i, v := range samples {
				_, high := side.low.Process(v)
				samples[i] = v*side.gain.next() + high*side.thin.next()
			}
		}
		left, right = left[count:], right[count:]
	}
}
