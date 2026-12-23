package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "phaser", Title: "Phaser", Group: "modulation",
		About: "A slow, chewy swirl",
		New:   func() Block { return wide(newPhaser()) },
		Parameters: []Parameter{
			sweepRate(0.02, 10, 0.4),
			sweepSync,
			percentKnob("depth", "Depth", 0, 55),
			{Name: "center", Title: "Center", Unit: "Hz", Min: 100, Max: 5000, Default: 800, Log: true},
			{Name: "feedback", Title: "Feedback", Unit: "%", Min: -90, Max: 90, Default: 30},
			switchKnob("stages", "Stages", 1, "2", "4", "6", "8", "10", "12"),
			spreadKnob(10),
			{Name: "mix", Title: "Mix", Unit: "%", Max: 50, Default: 50}, // more has shallower notches again
		}})
}

// phaser mixes the sound with itself through a chain of allpass filters,
// whose frequency a slow oscillator sweeps in octaves: where the chain turns
// the phase by half a turn the two cancel, a notch for every two stages. The
// filters are those of V. Zavalishin, "The Art of VA Filter Design", which stay
// stable while they move. The switch picks where to take the sound from the
// chain, and crossfades between two taps.
type phaser struct {
	oscillator oscillator
	knobs      eased
	distance   distance
	stages     crossfade
	sides      [2]struct {
		gain     slide
		feedback slide
		mix      mixer
		chain    [12]signal.Allpass
		block    signal.OffsetBlocker
		last     float32
	}
}

func newPhaser() *phaser { return &phaser{oscillator: newOscillator(0.4), stages: newCrossfade(1)} }

func (ph *phaser) ProcessStereo(left, right, knobs []float32, context *Context) {
	frequency := sweepTarget(knobs[0], knobs[1], context)
	for len(left) > 0 {
		count := min(len(left), span)
		phase, smoothed := ph.oscillator.span(frequency, count), ph.knobs.span(knobs)
		ph.stages.set(knobs[5])
		fade := ph.stages.part
		from, to := 2*ph.stages.from+1, 2*ph.stages.to+1
		center, feedback := signal.Log2(smoothed[3]), smoothed[4]/100
		mix := smoothed[7] / 100
		level := combLevel(mix, 0.8*feedback)
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &ph.sides[s]
			ph.stages.part = fade
			// a full sweep spans three octaves each way
			octave := center + (float32(s)-0.5)*smoothed[6]/50 + 3*smoothed[2]/100*signal.Triangle(phase+float32(s)*smoothed[6]/200)
			side.gain.to(signal.AllpassGain(min(signal.Exp2(octave), 20000)), count)
			side.feedback.to(feedback, count)
			side.mix.to(level*(1-mix), level*mix, count)
			chain := side.chain[:max(from, to)+1]
			for i, value := range samples {
				g := side.gain.next()
				output := value + side.feedback.next()*signal.Tanh(side.block.Process(side.last))
				var first, second float32
				for j := range chain {
					output = chain[j].Process(output, g)
					if j == from {
						first = output
					}
					if j == to {
						second = output
					}
				}
				side.last = blend(first, second, ph.stages.next())
				samples[i] = side.mix.next(value, side.last)
			}
		}
		ph.distance.process(left[:count], right[:count], beyond(smoothed[6]/100, 0.1))
		left, right = left[count:], right[count:]
	}
}
