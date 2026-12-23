package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "expander", Title: "Soft Expander", Group: "dynamics",
		About: "Lets quiet sounds sink, more gently than a gate",
		New:   func() Block { return linked(&expander{}) },
		Parameters: []Parameter{
			{Name: "threshold", Title: "Threshold", Unit: "dB", Min: -55, Max: -15, Default: -37},
			{Name: "ratio", Title: "Ratio", Min: 1, Max: 8, Default: 3, Log: true},
			{Name: "range", Title: "Range", Unit: "dB", Min: -40, Max: 0, Default: -24},
			timeKnob("attack", "Attack", 0.5, 100, 2),
			timeKnob("release", "Release", 20, 2000, 150),
			frequencyKnob("low-cut", "Detector low cut", 150, 3000, 150),
			frequencyKnob("high-cut", "Detector high cut", 500, 12000, 6000),
		}})
}

// expander turns what falls below the threshold down by the ratio, so that a note
// dies away sooner and hiss and hum go with it, without the door of a gate.
// It hears only what is between two frequencies: a thump or a hiss need not hold
// it open.
type expander struct {
	low, high               [2]signal.StateVariable
	from, to                glide
	peak                    float32
	cut                     float32 // in dB
	threshold, slope, floor ease
}

func (e *expander) gains(gains, left, right, knobs []float32) {
	first := e.from.aim(knobs[5])
	e.to.aim(knobs[6])
	attack, release, hold := pace(knobs[3]), pace(knobs[4]), pace(20)
	for i := range gains {
		moved := e.from.next()
		if e.to.next() || moved || first {
			first = false
			for side := range e.low {
				e.low[side].Tune(e.from.frequency(), math.Sqrt2/2)
				e.high[side].Tune(e.to.frequency(), math.Sqrt2/2)
			}
		}
		heard := [2]float32{left[i], right[i]}
		for side, v := range heard {
			_, _, v = e.low[side].Process(v)
			heard[side], _, _ = e.high[side].Process(v)
		}
		// knee of 6 dB
		under := e.threshold.next(knobs[0]) - ride(&e.peak, louder(heard[0], heard[1]), hold)
		cut := min(overshoot(under, e.slope.next(knobs[1]-1), 6), -e.floor.next(knobs[2]))
		speed := release
		if cut < e.cut {
			speed = attack
		}
		e.cut += speed * (cut - e.cut)
		gains[i] = fromDecibels(-e.cut)
	}
}
