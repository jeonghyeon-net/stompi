package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	parameters := echoKnobs(300, 72, 65,
		Parameter{Name: "distance", Title: "Distance", Unit: "%", Min: 20, Max: 100, Default: 60},
		percentKnob("wobble", "Wobble", 0, 75),
		percentKnob("oil", "Oil", 0, 65),
		Parameter{Name: "tone", Title: "Tone", Unit: "Hz", Min: 350, Max: 6000, Default: 1000, Log: true},
	)
	parameters[0].Min, parameters[0].Max = 100, 1000
	parameters[0].Title = "Turn"
	register(&Kind{Name: "oil-can", Title: "Oil Can Echo", Group: "delay",
		About: "Murky, seasick echoes that warble on a disc in oil",
		New:   newOilCan, Parameters: parameters})
}

// oilCan keeps the sound as a charge on a disc that turns in a can of oil. One
// wiper writes and another, some way behind it, reads. What it leaves comes by
// again once a turn, so only the first echo is as far off as the wipers are.
// The charge leaks into its surroundings, and the belt pulls unevenly: the
// pitch and the level sway with the turns.
type oilCan struct {
	echo
	line         *signal.Delay
	reel         reel
	wiper        signal.Smooth
	turn         float32
	belt         drift
	sway         signal.Smooth
	preamplifier preamplifier
	dull, thin   signal.StateVariable
	charge       signal.OnePole
	tone         tuned
	leak         [3]*signal.Line
	late         float32 // frames that the leaks take
}

func newOilCan() Block {
	can := &oilCan{line: newLine(1), belt: drift{seed: 11}, preamplifier: newPreamplifier(0.15)}
	can.thin.Tune(180, 0.7)
	for i, milliseconds := range [3]float32{4.3, 7.1, 11.9} {
		frames := int(milliseconds * Rate / 1000)
		can.leak[i] = signal.NewLine(frames)
		can.late += float32(frames)
	}
	return can
}

func (o *oilCan) Process(samples, knobs []float32, context *Context) {
	if o.asleep(samples, samples, knobs, context) {
		return
	}
	o.time = min(o.time, Rate)
	distance, oil := knobs[4]/100, knobs[6]/100
	if o.wiper.Value == 0 {
		o.wiper.Value = distance
	}
	o.dull.Tune(o.tone.next(knobs[7]), 1.6)
	o.charge.Tune(9000 * signal.Exp2(-2.6*oil))
	driven := o.preamplifier.drive(samples, 2)
	bend := 0.0062 * knobs[5] * knobs[5] / 10000 // of a turn, at most a semitone and a half
	leak := 0.75 * oil
	for i, in := range samples {
		turn := o.reel.next(o.time, 0.4)
		o.turn = cycle(o.turn, 1/turn)
		uneven := signal.Sine(o.turn) + 0.4*signal.Sine(2*o.turn+0.3) + 0.8*o.belt.next()
		sway := follow(&o.sway, bend)
		pull := turn * sway * (2.2 + uneven)
		output := ago(o.line, max(turn*follow(&o.wiper, distance)-o.late, 0)+pull+1)
		output *= 1 - min(30*sway, 0.3)*(1+signal.Sine(o.turn+0.4))

		charge, _ := o.charge.Process(driven[i] + o.back()*ago(o.line, turn-o.late+pull))
		for _, line := range o.leak {
			charge = allpass(line, charge, leak)
		}
		o.line.Write(0.7 * signal.Tanh(charge/0.7))
		output, _, _ = o.dull.Process(output)
		_, _, output = o.thin.Process(output)
		samples[i] = o.mix(in, 1.05*output)
	}
	o.update(len(samples))
}
