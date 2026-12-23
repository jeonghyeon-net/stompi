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
		lamps  [2]lamp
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
		// the shorter the pulse, the louder
		mode, short := choice(knobs[3], 6), 0.5-smoothed[4]/100
		loud := 1 + 0.0055*smoothed[2]
		if mode >= 4 {
			loud *= 1 + 0.0033*smoothed[2]
		}
		loud *= 1 + 0.01*smoothed[2]*max(short*[6]float32{1, 0, 0, 1.3, -1.2, 1.2}[mode], 0)
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &t.sides[s]
			for j := range side.edge {
				// the more the sides are apart, the later are the lows on each
				at := bent(phase+float32(s)*smoothed[5]/200+float32(1-j)*smoothed[5]/400, smoothed[4]/100)
				level := signal.Sine(at)
				switch mode {
				case 1:
					level *= 2*float32(j) - 1
				case 2:
					// a flash shuts the photo resistor at once, and it opens again slowly
					flash := float32(0)
					if at < 0.15 {
						flash = 1
					}
					level = 1 - 2*side.lamps[j].next(flash, t.oscillator.frequency.Value*float32(count))
				case 3:
					level = 1
					if at >= 0.4 {
						level = -1
					}
				case 4:
					level = 2*at*at*at - 1
				case 5:
					level = 2*(1-at)*(1-at)*(1-at) - 1
				}
				edge := &side.edge[j]
				edge[0] += 0.2 * (loud*swell(level, smoothed[2]/100) - edge[0])
				edge[1] += 0.2 * (edge[0] - edge[1])
				side.halves.gain[j].to(edge[1], count)
			}
			side.halves.process(samples, 800)
		}
		left, right = left[count:], right[count:]
	}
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

// squash bends a sine towards a square, as tanh(2.5 s) / tanh(2.5).
func squash(sample float32) float32 { return signal.Tanh(2.5*sample) * 1.01357 }

// swell is the gain of an oscillator from -1 to 1: 1 at the top and 1 - depth at the
// bottom.
func swell(level, depth float32) float32 { return 1 - depth*(1-level)*0.5 }

// harmonic turns the lows up while it turns the highs down, and back, as old
// valve amps did: it sways between dark and bright.
type harmonic struct {
	oscillator oscillator
	knobs      eased
	sides      [2]halves
}

func (h *harmonic) ProcessStereo(left, right, knobs []float32, context *Context) {
	frequency := sweepTarget(knobs[0], knobs[1], context)
	for len(left) > 0 {
		count := min(len(left), span)
		phase, smoothed := h.oscillator.span(frequency, count), h.knobs.span(knobs)
		balance := smoothed[5] / 100
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			halves := &h.sides[s]
			for j := range halves.gain {
				// far apart, the highs lag behind the lows as well
				wave := squash(signal.Sine(bent(phase+float32(s)*smoothed[6]/200+float32(j)*smoothed[6]/400, smoothed[4]/100)))
				wave *= 1 - 2*float32(j)
				halves.gain[j].to((1+0.005*smoothed[2])*swell(wave, smoothed[2]/100)*min(1, 1+(2*float32(j)-1)*balance), count)
			}
			halves.process(samples, smoothed[3])
		}
		left, right = left[count:], right[count:]
	}
}
