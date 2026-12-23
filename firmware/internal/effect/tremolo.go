package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "tremolo", Title: "Tremolo", Group: "modulation",
		About: "Volume that pulses, soft or square",
		New:   func() Block { return wide(newTremolo()) },
		Parameters: []Parameter{
			sweepRate(0.2, 20, 5),
			sweepSync,
			percentKnob("depth", "Depth", 0, 92),
			switchKnob("mode", "Mode", 0, "classic", "harmonic", "optical", "square", "rise", "fall"),
			halfKnob,
			spreadKnob(0),
		}})
	register(&Kind{Name: "harmonic", Title: "Harmonic Tremolo", Group: "modulation",
		About: "Lows and highs take turns, soft and swirling",
		New:   func() Block { return wide(&harmonic{oscillator: newOscillator(3.5)}) },
		Parameters: []Parameter{
			sweepRate(0.2, 20, 3.5),
			sweepSync,
			percentKnob("depth", "Depth", 0, 95),
			{Name: "split", Title: "Split", Unit: "Hz", Min: 150, Max: 3000, Default: 600, Log: true},
			halfKnob,
			{Name: "balance", Title: "Low / high", Unit: "%", Min: -100, Max: 100},
			spreadKnob(25),
		}})
}

// tremolo turns the level up and down. Classic is a sine; harmonic turns the lows and the highs in turns; optical
// drives a lamp and a photo resistor; square chops; rise and fall swell and
// strike. The width is how much of a period the first half takes. The edges
// are rounded off in about 3 ms.
type tremolo struct {
	oscillator oscillator
	knobs      eased
	sides      [2]struct {
		lamp   lamp
		edge   [2][2]float32
		halves halves
	}
}

func newTremolo() *tremolo { return &tremolo{oscillator: newOscillator(5)} }

func (t *tremolo) ProcessStereo(left, right, knobs []float32, context *Context) {
	frequency := sweepTarget(knobs[0], knobs[1], context)
	for len(left) > 0 {
		count := min(len(left), span)
		phase, smoothed := t.oscillator.span(frequency, count), t.knobs.span(knobs)
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &t.sides[s]
			at := bent(phase+float32(s)*smoothed[5]/200, smoothed[4]/100)
			wave := signal.Sine(at)
			low := wave
			high := low
			switch choice(knobs[3], 6) {
			case 1:
				high = -low
			case 2:
				// a flash shuts the light resistor at once, and it opens again slowly
				low = 1 - 2*side.lamp.next(squareOf(at), t.oscillator.frequency.Value*float32(count))
				high = low
			case 3:
				low = 1
				if at >= 0.4 {
					low = -1
				}
				high = low
			case 4:
				low = 2*at*at*at - 1
				high = low
			case 5:
				low = 2*(1-at)*(1-at)*(1-at) - 1
				high = low
			}
			for j, m := range [2]float32{low, high} {
				edge := &side.edge[j]
				edge[0] += 0.2 * (m - edge[0])
				edge[1] += 0.2 * (edge[0] - edge[1])
				side.halves.gain[j].to((1+0.0045*smoothed[2])*swell(edge[1], smoothed[2]/100), count)
			}
			side.halves.process(samples, 800)
		}
		left, right = left[count:], right[count:]
	}
}

// squareOf is a flash at the start of a period.
func squareOf(phase float32) float32 {
	if phase < 0.15 {
		return 1
	}
	return 0
}

// halves turns the lows and the highs of a side.
type halves struct {
	split signal.StateVariable
	gain  [2]slide
}

func (b *halves) process(samples []float32, frequency float32) {
	// Q 0.5: the low pass less the high pass is an allpass, so the bands sum flat
	b.split.Tune(frequency, 0.5)
	for i, v := range samples {
		low, _, high := b.split.Process(v)
		samples[i] = low*b.gain[0].next() - high*b.gain[1].next()
	}
}

// squash bends a sine towards a square, as tanh(s) / tanh(1).
func squash(sample float32) float32 { return signal.Tanh(sample) * 1.31304 }

// swell is the gain of an oscillator from -1 to 1: 1 at the top and 1 - depth at the
// bottom.
func swell(level, depth float32) float32 { return 1 - depth*(1-level)*0.5 }

// harmonic turns the lows up while it turns the highs down, and back, as old
// valve amps did: it sways between dark and bright.
type harmonic struct {
	oscillator oscillator
	knobs      eased
	distance   distance
	sides      [2]halves
}

func (h *harmonic) ProcessStereo(left, right, knobs []float32, context *Context) {
	frequency := sweepTarget(knobs[0], knobs[1], context)
	for len(left) > 0 {
		count := min(len(left), span)
		phase, smoothed := h.oscillator.span(frequency, count), h.knobs.span(knobs)
		balance := smoothed[5] / 100
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			wave := squash(signal.Sine(bent(phase+float32(s)*smoothed[6]/200, smoothed[4]/100)))
			halves := &h.sides[s]
			halves.gain[0].to((1+0.004*smoothed[2])*swell(wave, smoothed[2]/100)*min(1, 1-balance), count)
			halves.gain[1].to((1+0.004*smoothed[2])*swell(-wave, smoothed[2]/100)*min(1, 1+balance), count)
			halves.process(samples, smoothed[3])
		}
		h.distance.process(left[:count], right[:count], beyond(smoothed[6]/100, 0.25))
		left, right = left[count:], right[count:]
	}
}
