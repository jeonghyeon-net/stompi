package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "twin-phaser", Title: "Twin Phaser", Group: "modulation",
		About: "Two phasers that chase each other",
		New:   func() Block { return wide(newTwinPhaser()) },
		Parameters: []Parameter{
			sweepRate(0.05, 18, 0.35),
			sweepSync,
			switchKnob("sweep", "Second sweep", 0, "its own", "together", "against"),
			Parameter{Name: "second", Title: "Second rate", Unit: "Hz", Min: 0.05, Max: 18, Default: 1.9, Log: true}.with("sweep", 0),
			switchKnob("route", "Route", 0, "in a row", "side by side"),
			switchKnob("shape", "Shape", 0, "round", "square"),
			percentKnob("depth", "Depth", 0, 65),
			percentKnob("feedback", "Feedback", 0, 45),
		}})
}

// twinPhaser is two phasers of six stages, each with a lamp and photo resistors,
// and two oscillators, as in the big box of 1975: in a row their notches cross, side
// by side each has a speaker of its own.
type twinPhaser struct {
	first, second oscillator
	knobs         eased
	edge          [2][2]float32
	sweeping      [2][2]sweeping // of each side
	level         slide
}

func newTwinPhaser() *twinPhaser {
	phaser := &twinPhaser{first: newOscillator(0.35), second: newOscillator(1.9)}
	for s := range phaser.sweeping {
		phaser.sweeping[s] = [2]sweeping{newSweeping(6), newSweeping(6)}
	}
	return phaser
}

func (t *twinPhaser) ProcessStereo(left, right, knobs []float32, context *Context) {
	frequency := sweepTarget(knobs[0], knobs[1], context)
	for len(left) > 0 {
		count := min(len(left), span)
		smoothed := t.knobs.span(knobs)
		phases := [2]float32{t.first.span(frequency, count), t.second.span(knobs[3], count)}
		switch choice(knobs[2], 3) {
		case 1:
			phases[1] = phases[0]
		case 2:
			phases[1] = phases[0] + 0.5
		}
		var octaves [2]float32
		for i, phase := range phases {
			wave := signal.Sine(phase)
			if knobs[5] > 0.5 {
				wave = min(max(8*wave, -1), 1)
			}
			// a photo resistor takes some ms
			edge := &t.edge[i]
			edge[0] += 0.15 * (wave - edge[0])
			edge[1] += 0.15 * (edge[0] - edge[1])
			octaves[i] = 9.4 + 0.5*float32(i) + 2.6*smoothed[6]/100*edge[1]
		}
		feedback := 0.85 * smoothed[7] / 100
		// both ring where they meet
		t.level.to(1-0.75*feedback*feedback*smoothed[6]/100*(1-0.35*smoothed[4]), count)
		level := t.level
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			own, other := &t.sweeping[s][s], &t.sweeping[s][1-s]
			own.aim(octaves[s], feedback, 0.5, count)
			own.process(samples)
			// side by side, the other one lets everything through
			other.aim(octaves[1-s], feedback*(1-smoothed[4]), 0.5*(1-smoothed[4]), count)
			other.process(samples)
			t.level = level
			for i := range samples {
				samples[i] *= t.level.next()
			}
		}
		left, right = left[count:], right[count:]
	}
}
