package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "dimension", Title: "Wide Chorus", Group: "modulation",
		About: "Width without any wobble",
		New:   func() Block { return wide(newDimension()) },
		Params: []Param{
			switchKnob("mode", "Mode", 2, "1", "2", "3", "4"),
			toneKnob(9000),
			lowCutKnob(200),
			spreadKnob(100),
			percentKnob("mix", "Mix", 0, 75),
		}})
}

// dimensions are what the four buttons do: the rate, the delay and its swing
// in ms, and how loud the second voice is.
var dimensions = [4][4]float32{
	{0.25, 1.2, 0.4, 0}, {0.5, 2.5, 0.9, 0.3}, {0.35, 4, 2, 0.6}, {0.6, 9, 4, 1},
}

// dimension widens the sound without a sweep that one can hear: a triangle
// moves the voices of the two sides against each other, so that while one is
// sharp the other is as flat, and a little of each goes to the other side
// upside down.
type dimension struct {
	lfo          lfo
	knobs        eased
	mode         eased
	delay, swing creep
	mix          [2]mixer
	sides        [2]struct {
		line *signal.Delay
		at   [2]slide
		tint tint
		more slide // of the second voice
	}
}

func newDimension() *dimension {
	d := &dimension{lfo: newLFO(0.35)}
	for s := range d.sides {
		d.sides[s].line = signal.NewDelay(Rate / 18)
	}
	return d
}

func (d *dimension) ProcessStereo(l, r, p []float32, _ *Context) {
	for len(l) > 0 {
		n := min(len(l), span)
		k, m := d.knobs.span(p), d.mode.span(dimensions[choice(p[0], 4)][:])
		phase := d.lfo.span(m[0], n)
		delay, swing := d.delay.span(m[1]*Rate/1000), d.swing.span(m[2]*Rate/1000)
		dry, wet := equal(k[4] / 100)
		for s := range d.sides {
			side := &d.sides[s]
			delay := delay * (1 + float32(s)*k[3]/130)
			turn := swing * signal.Triangle(phase+float32(s)*k[3]/200)
			side.at[0].to(delay+turn, n)
			side.at[1].to(1.6*delay-turn, n)
			d.mix[s].to(dry, wet, n)
			side.more.to(m[3], n)
			side.tint.tune(k[2], k[1])
		}
		x, y, cross := l[:n], r[:n], 0.003*k[3]
		for i := range x {
			var w [2]float32
			for s, v := range [2]float32{x[i], y[i]} {
				side := &d.sides[s]
				side.line.Write(v)
				w[s] = side.tint.process(side.line.Read(side.at[0].next())+side.more.next()*side.line.Read(side.at[1].next())) * 1.6
			}
			x[i] = d.mix[0].next(x[i], w[0]-cross*w[1])
			y[i] = d.mix[1].next(y[i], w[1]-cross*w[0])
		}
		l, r = l[n:], r[n:]
	}
}
