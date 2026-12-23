package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "random-phaser", Title: "Random Phaser", Group: "modulation",
		About: "Hops or wanders, and never the same way twice",
		New:   func() Block { return wide(newRandomPhaser()) },
		Parameters: []Parameter{
			sweepRate(0.2, 20, 5),
			{Name: "sync", Title: "Sync", Choices: Notes, Max: float32(len(Notes) - 1), Default: 0},
			percentKnob("range", "Range", 0, 70),
			frequencyKnob("center", "Center", 150, 4000, 800),
			percentKnob("smooth", "Smooth", 0, 8),
			{Name: "feedback", Title: "Feedback", Unit: "%", Min: -95, Max: 95, Default: 55},
			percentKnob("spread", "Spread", 0, 50),
			{Name: "mix", Title: "Mix", Unit: "%", Max: 50, Default: 50},
		}})
}

// randomPhaser holds its notches at a new place at each step, at random. Smooth
// takes longer and longer to go there, until it only drifts. The right side goes
// more its own way, and between the steps of the left, the more they spread.
type randomPhaser struct {
	clock oscillator
	knobs eased
	dice  dice
	sides [2]struct {
		sweeping
		last, aim float32 // phase, and where to go
		at        [2]float32
	}
}

func newRandomPhaser() *randomPhaser {
	phaser := &randomPhaser{clock: newOscillator(5)}
	for s := range phaser.sides {
		phaser.sides[s].sweeping = newSweeping(6)
	}
	return phaser
}

func (r *randomPhaser) ProcessStereo(left, right, knobs []float32, context *Context) {
	rate := sweepTarget(knobs[0], knobs[1], context)
	for len(left) > 0 {
		count := min(len(left), span)
		phase, smoothed := r.clock.span(rate, count), r.knobs.span(knobs)
		smooth := smoothed[4] / 100
		pace := settle(1/(0.003*Rate+1.2*smooth*smooth*Rate/r.clock.frequency.Value), count)
		wide := smoothed[2] / 100 * (3 + 1.5*smooth) // what glides does not get as far
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &r.sides[s]
			spread := float32(s) * smoothed[6] / 100
			at := phase + 0.5*spread
			if at >= 1 {
				at--
			}
			if at < side.last {
				next := r.dice.next()
				if d := next - side.aim; max(d, -d) < 0.4 { // at least a good step away
					next = -next
				}
				side.aim = next
			}
			side.last = at
			aim := blend(r.sides[0].aim, side.aim, spread)
			side.at[0] += pace * (aim - side.at[0])
			side.at[1] += pace * (side.at[0] - side.at[1])
			side.sweeping.aim(signal.Log2(smoothed[3])+wide*side.at[1]+(2*float32(s)-1)*0.01*smoothed[6], smoothed[5]/100, smoothed[7]/100, count)
			side.process(samples)
		}
		left, right = left[count:], right[count:]
	}
}
