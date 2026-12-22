package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	parameters := echoKnobs(420, 35, 32, cutKnobs(120, 12000,
		switchKnob("wave", "Wave", 0, "triangle", "square", "random", "touch"),
		Parameter{Name: "rate", Title: "Rate", Unit: "Hz", Min: 0.1, Max: 10, Default: 0.8, Log: true}.with("wave", 0, 1, 2),
		percentKnob("depth", "Depth", 0, 45),
		percentKnob("spread", "Spread", 0, 100),
	)...)
	parameters[0].Min = 5
	register(&Kind{Name: "rack-delay", Title: "Rack Delay", Group: "delay",
		About: "Crisp, wide repeats that sway, from a studio rack",
		New:   func() Block { return wide(newRackDelay()) }, Parameters: parameters})
}

// rackDelay is an early digital delay of a studio. Its clock is swept by a wave of
// a choice of shapes, or by how hard one plays, which bends each repeat a little
// further out of tune; the sides sway against each other.
type rackDelay struct {
	echo
	cuts       [2]cuts
	lines      [2]*signal.Delay
	reel       reel
	oscillator oscillator
	chance     drift
	random     float32
	was        float32
	touch      signal.Envelope
	sway       [2]float32
	depth      signal.Smooth
	air        [2]signal.Section
}

func newRackDelay() *rackDelay {
	rack := &rackDelay{lines: [2]*signal.Delay{newLine(1), newLine(1)}, oscillator: newOscillator(0.8), chance: drift{seed: 21}}
	rack.touch.Times(0.005, 0.15)
	for i := range rack.air {
		rack.air[i].Set(signal.HighShelf.At(2500, 0.7, 4))
	}
	return rack
}

func (r *rackDelay) ProcessStereo(left, right, knobs []float32, context *Context) {
	if r.asleep(left, right, knobs, context) {
		return
	}
	r.cuts[0].tune(knobs[4], knobs[5])
	r.cuts[1].tune(knobs[4], knobs[5])
	wave, rate, spread := choice(knobs[6], 4), knobs[7], knobs[9]/100
	if wave == 3 {
		rate = 1
	}
	// a slow wave has to go further for the same bend of the pitch
	depth := min(0.03*Rate*knobs[8]*knobs[8]/10000/(4*rate), 0.4*r.time, 0.02*Rate)
	var wetLeft, wetRight [MaxFrames]float32
	for i := range left {
		phase := r.oscillator.next(rate)
		if phase < r.was {
			r.random = 2*r.chance.random() - 1
		}
		r.was = phase
		var to float32
		switch wave {
		case 0:
			to = signal.Triangle(phase)
		case 1:
			if to = 1; phase > 0.5 {
				to = -1
			}
		case 2:
			to = r.random
		default:
			to = min(8*r.touch.Next(0.5*(left[i]+right[i])), 2) - 1
		}
		for side, to := range [2]float32{to, to * (1 - 2*spread)} {
			r.sway[side] += 0.0012 * (to - r.sway[side])
		}
		at, deep := r.reel.next(r.time, 0.2), follow(&r.depth, depth)
		a, b := ago(r.lines[0], at+deep*(1+r.sway[0])), ago(r.lines[1], at+deep*(1+r.sway[1]))
		back := r.back()
		r.lines[0].Write(signal.Bound(r.cuts[0].cut(left[i] + back*a)))
		r.lines[1].Write(signal.Bound(r.cuts[1].cut(right[i] + back*b)))
		wetLeft[i], wetRight[i] = a, b
	}
	signal.Filter(wetLeft[:len(left)], &r.air[0])
	signal.Filter(wetRight[:len(left)], &r.air[1])
	for i := range left {
		left[i], right[i] = r.mixStereo(left[i], right[i], 0.95*wetLeft[i], 0.95*wetRight[i])
	}
	r.update(len(left))
}
