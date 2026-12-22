package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "frequency", Title: "Frequency Shifter", Group: "modulation",
		About: "Shifts every overtone alike, for bells and drones",
		New:   func() Block { return wide(newFrequency()) },
		Params: []Param{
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
		line    *signal.Delay
		at      slide
		hilbert signal.Hilbert
		way     slide
		low     signal.OnePole
		block   signal.OffsetBlocker
		mix     mixer
		fb      slide
	}
}

func newFrequency() *frequency {
	f := &frequency{}
	for s := range f.sides {
		f.sides[s].line = signal.NewDelay(Rate/2 + 4)
	}
	return f
}

func (f *frequency) ProcessStereo(l, r, p []float32, c *Context) {
	time := p[3] / 1000
	if s := Seconds(p[4], c); s > 0 {
		for time = s; time > 0.5; time /= 2 {
		}
	}
	direction := choice(p[1], 3)
	for len(l) > 0 {
		n := min(len(l), span)
		k := f.knobs.span(p)
		if f.delay == 0 {
			f.delay = time * Rate
		}
		// as a tape speeds up or slows down to a new time
		most := 0.5 * float32(n)
		f.delay += min(max(time*Rate-f.delay, -most), most)
		start := f.spin
		start.Tune(k[0])
		dry, wet := equal(k[6] / 100)
		for s, x := range [2][]float32{l[:n], r[:n]} {
			side := &f.sides[s]
			spin := start
			way := float32(1)
			if direction == 1 || direction == 2 && s == 1 {
				way = -1
			}
			side.way.to(side.way.now+0.1*(way-side.way.now), n)
			side.at.to(f.delay, n)
			side.low.Tune(k[5])
			side.fb.to(0.85*k[2]/100, n)
			side.mix.to(dry, wet, n)
			for i, v := range x {
				cos, sin := side.hilbert.Process(v + side.fb.next()*side.line.Read(side.at.next()))
				spin.Next()
				y, _ := side.low.Process(cos*spin.Cos - side.way.next()*sin*spin.Sin)
				side.line.Write(signal.Tanh(side.block.Process(y)))
				x[i] = side.mix.next(v, y)
			}
			f.spin = spin
		}
		l, r = l[n:], r[n:]
	}
}
