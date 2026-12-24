package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	parameters := echoKnobs(290, 58, 58, cutKnobs(250, guitarHigh,
		switchKnob("wave", "Wave", 0, "triangle", "square", "random", "touch"),
		Parameter{Name: "rate", Title: "Rate", Unit: "Hz", Min: 0.1, Max: 10, Default: 0.7, Log: true}.with("wave", 0, 1, 2),
		percentKnob("depth", "Depth", 0, 65),
		percentKnob("spread", "Spread", 0, 70),
	)...)
	parameters[0].Min = 5
	register(&Kind{Name: "rack-delay", Title: "Rack Delay", Group: "delay",
		About: "Glassy repeats that shimmer as a chorus, from a studio rack",
		New:   func() Block { return wide(newRackDelay()) }, Parameters: parameters})
}

// rackLate is how far behind the two doubles of each side come, in frames.
var rackLate = [2][2]float32{{0.05 * Rate, 0.13 * Rate}, {0.08 * Rate, 0.17 * Rate}}

// rackDelay is an early digital delay of a studio. Its time is swept by a triangle, or
// by each stroke, and that bends each repeat a little further out of tune. The
// square and the random wave move its clock: what was written at one speed and is
// read at another is out of tune by a step, until all of it has been read. Spread doubles
// each repeat: over the one that is in time comes a second, behind it and bent the other
// way, from the other side and at another distance in each jack. Together they shimmer
// as a chorus. Its converters are all glass.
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
	usual      signal.Smooth // how hard one played of late
	clock      *signal.Delay // the wave, as far back as the sound
	speed      float32       // of the clock now, from -1 to 1
	bend       [2]float32    // frames
	air        [2]signal.Section
	over       signal.Smooth // how loud the doubles are
}

func newRackDelay() *rackDelay {
	rack := &rackDelay{lines: [2]*signal.Delay{newLine(1), newLine(1)}, clock: newLine(1), oscillator: newOscillator(0.7), chance: drift{seed: 21}}
	rack.allowed = 0.8
	rack.touch.Times(0.005, 0.15)
	for i := range rack.air {
		rack.air[i].Set(signal.HighShelf.At(2200, 0.7, 8))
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
	deep := knobs[8] * knobs[8] / 10000
	// a slow wave has to go further for the same bend of the pitch
	depth := min(0.045*Rate*deep/(4*rate), 0.4*r.time, 0.02*Rate)
	const semitone = 0.0578 // of a clock
	most, step := semitone*max(deep, 0.2), 0.75*semitone*knobs[8]/100
	if wave == 3 {
		most = 2 * step
	}
	var wetLeft, wetRight [MaxFrames]float32
	for i := range left {
		phase := r.oscillator.next(rate)
		if phase < r.was || phase >= 0.5 && r.was < 0.5 {
			// far enough from the last one to be heard
			if r.random += 0.7 + 0.6*r.chance.random(); r.random > 1 {
				r.random -= 2
			}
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
			to = 1.3 * r.random
		default:
			hard := r.touch.Next(0.5 * (left[i] + right[i]))
			r.usual.Value += (hard - r.usual.Value) / (0.3 * Rate)
			to = min(max(4*(hard/(r.usual.Value+0.003)-1.1), 0), 2) - 1
		}
		at := r.reel.next(r.time, 0.2)
		r.speed += 0.004 * (to - r.speed)
		r.clock.Write(r.speed)
		for side, part := range [2]float32{1, -1} {
			bend := &r.bend[side]
			if wave == 1 || wave == 2 {
				then := r.clock.At(int(at + *bend))
				// where it settles keeps it from wandering off
				*bend += part*step*(then-r.speed) - 1e-6*(*bend+part*step*at*r.speed)
			} else {
				*bend += min(max(0.0012*(depth*(1+to*part)-*bend), -most), most)
			}
		}
		a, b := ago(r.lines[0], at+r.bend[0]), ago(r.lines[1], at+r.bend[0])
		over := r.over.Next(spread)
		own, double := 0.7-0.45*over, 1.05*over
		wetLeft[i] = own*a + double*(ago(r.lines[1], at+r.bend[1]+rackLate[0][0])+ago(r.lines[0], at+r.bend[1]+rackLate[0][1]))
		wetRight[i] = own*b + double*(ago(r.lines[0], at+r.bend[1]+rackLate[1][0])+ago(r.lines[1], at+r.bend[1]+rackLate[1][1]))
		back := r.back()
		r.lines[0].Write(signal.Bound(r.cuts[0].cut(left[i] + back*a)))
		r.lines[1].Write(signal.Bound(r.cuts[1].cut(right[i] + back*b)))
	}
	signal.Filter(wetLeft[:len(left)], &r.air[0])
	signal.Filter(wetRight[:len(left)], &r.air[1])
	for i := range left {
		left[i], right[i] = r.mixStereo(left[i], right[i], wetLeft[i], wetRight[i])
	}
	r.update(len(left))
}
