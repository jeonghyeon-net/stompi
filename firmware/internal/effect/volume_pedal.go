package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "volume-pedal", Title: "Volume Pedal", Group: "utility",
		About: "A treadle for swells and fades by foot",
		New:   func() Block { return linked(&volumePedal{}) },
		Parameters: []Parameter{
			percentKnob("position", "Position", 0, 100),
			{Name: "heel", Title: "Heel", Unit: "dB", Min: -60, Max: 0, Default: -60},
			{Name: "toe", Title: "Toe", Unit: "dB", Min: -12, Max: 12, Default: 0},
			{Name: "curve", Title: "Curve", Min: -100, Max: 100, Default: 0},
			percentKnob("dulling", "Dulling", 0, 0),
		}})
}

// volumePedal is a volume between a heel and a toe, which a foot sets. Dulling
// lets the highs go first, as a cable does behind a passive pedal.
type volumePedal struct {
	at, heel, toe, bend, dulling ease
	top                          [2]signal.OnePole
	highs                        [MaxFrames]float32
}

func (v *volumePedal) gains(gains, _, _, knobs []float32) {
	heel, toe := signal.Gain(knobs[1]), signal.Gain(knobs[2])
	if knobs[1] <= -60 {
		heel = 0
	}
	// at its middle the curve is that of a volume knob: a quarter halfway
	bend := signal.Exp2(1 - knobs[3]/50)
	for i := range gains {
		at := v.at.next(knobs[0] / 100)
		part := tapered(at, v.bend.next(bend))
		from := v.heel.next(heel)
		gains[i] = from + part*(v.toe.next(toe)-from)
		v.highs[i] = 1 - v.dulling.next(knobs[4]/100)*(1-at*at)
	}
}

func tapered(base, power float32) float32 {
	if base < 1e-4 {
		return 0
	}
	return signal.Exp2(power * signal.Log2(base))
}

func (v *volumePedal) voice(side int, samples, gains, _ []float32) {
	top := &v.top[side]
	top.Tune(350)
	for i, sample := range samples {
		low, high := top.Process(sample)
		samples[i] = gains[i] * (low + v.highs[i]*high)
	}
}
