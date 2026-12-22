package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "frequency", Title: "Frequency Shifter", Group: "modulation",
		About: "Shifts every overtone alike, for bells and drones",
		New:   func() Block { return wide(newFrequency()) },
		Parameters: []Parameter{
			{Name: "shift", Title: "Shift", Unit: "Hz", Min: 0.1, Max: 1500, Default: 60, Log: true},
			switchKnob("direction", "Direction", 0, "up", "down", "apart"),
			percentKnob("feedback", "Feedback", 0, 60),
			{Name: "time", Title: "Time", Unit: "ms", Min: 1, Max: 500, Default: 90, Log: true},
			sweepSync,
			toneKnob(8000),
			percentKnob("mix", "Mix", 0, 60),
		}})
}

// frequency moves every partial by as many Hz, not by a ratio as a change of
// pitch does, so that they are in tune no more. Fed back through a delay each
// repeat goes further up or down, in a spiral; a shift of a few Hz makes an
// endless phaser. Apart, the left goes up while the right goes down.
type frequency struct {
	knobs eased
	delay float32 // in frames
	spin  signal.Spin
	sides [2]struct {
		line     *signal.Delay
		at       slide
		hilbert  signal.Hilbert
		way      slide
		low      signal.OnePole
		block    signal.OffsetBlocker
		mix      mixer
		feedback slide
	}
}

func newFrequency() *frequency {
	frequency := &frequency{}
	for s := range frequency.sides {
		frequency.sides[s].line = signal.NewDelay(Rate/2 + 4)
	}
	return frequency
}

func (f *frequency) ProcessStereo(left, right, knobs []float32, context *Context) {
	time := knobs[3] / 1000
	if s := Seconds(knobs[4], context); s > 0 {
		for time = s; time > 0.5; time /= 2 {
		}
	}
	direction := choice(knobs[1], 3)
	for len(left) > 0 {
		count := min(len(left), span)
		smoothed := f.knobs.span(knobs)
		if f.delay == 0 {
			f.delay = time * Rate
		}
		// as a tape speeds up or slows down to a new time
		most := 0.5 * float32(count)
		f.delay += min(max(time*Rate-f.delay, -most), most)
		start := f.spin
		start.Tune(smoothed[0])
		dry, wet := equal(smoothed[6] / 100)
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &f.sides[s]
			spin := start
			way := float32(1)
			if direction == 1 || direction == 2 && s == 1 {
				way = -1
			}
			side.way.to(side.way.now+0.1*(way-side.way.now), count)
			side.at.to(f.delay, count)
			side.low.Tune(smoothed[5])
			side.feedback.to(0.85*smoothed[2]/100, count)
			side.mix.to(dry, wet, count)
			for i, value := range samples {
				cosine, sine := side.hilbert.Process(value + side.feedback.next()*side.line.Read(side.at.next()))
				spin.Next()
				y, _ := side.low.Process(cosine*spin.Cosine - side.way.next()*sine*spin.Sine)
				side.line.Write(signal.Tanh(side.block.Process(y)))
				samples[i] = side.mix.next(value, y)
			}
			f.spin = spin
		}
		left, right = left[count:], right[count:]
	}
}
