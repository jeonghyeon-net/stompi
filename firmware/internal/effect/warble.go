package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "warble", Title: "Worn Tape", Group: "modulation",
		About: "A tired tape machine that drops out",
		New:   func() Block { return wide(newWarble()) },
		Params: []Param{
			sweepRate(0.1, 4, 0.6),
			sweepSync,
			percentKnob("wow", "Wow", 0, 50),
			percentKnob("flutter", "Flutter", 0, 40),
			percentKnob("drops", "Dropouts", 0, 50),
			percentKnob("age", "Age", 0, 50),
			spreadKnob(30),
		}})
}

// warble is a tape or a record that has been played too often: the hole is off
// its middle, which makes a slow wow; the capstan flutters; now and then the
// sound drops out for a moment; and age has taken the highs and the lows. It
// adds no hiss.
type warble struct {
	lfo     lfo
	flutter [2]signal.Oscillator
	knobs   eased
	dice    dice
	sides   [2]struct {
		line              *signal.Delay
		wander, drop, dip float32
		at, level         slide
		wait              int // frames to the next change of a drop
		tint              tint
	}
}

func newWarble() *warble {
	w := &warble{lfo: newLFO(0.6)}
	for s := range w.sides {
		w.sides[s].line = signal.NewDelay(Rate / 20)
	}
	return w
}

func (w *warble) ProcessStereo(l, r, p []float32, c *Context) {
	hz := sweepTarget(p[0], p[1], c)
	for len(l) > 0 {
		n := min(len(l), span)
		phase, k := w.lfo.span(hz, n), w.knobs.span(p)
		a, b := w.flutter[0].Next(6.3*float32(n)), w.flutter[1].Next(9.7*float32(n))
		// at most a semitone and a half, whatever the rate
		wow := k[2] / 100 * min(0.012, 0.015/w.lfo.hz.Value) * Rate
		flutter := k[3] / 100 * 0.0014 * Rate
		age := k[5] / 100
		for s, x := range [2][]float32{l[:n], r[:n]} {
			side := &w.sides[s]
			turn := float32(s) * k[6] / 200
			side.wander += 0.004 * (w.dice.next() - side.wander)
			wander, dip := side.wander, side.dip
			if s == 1 {
				wander = blend(w.sides[0].wander, wander, k[6]/100)
				dip = blend(w.sides[0].dip, dip, k[6]/100)
			}
			side.at.to(2+wow*(1+signal.Sine(phase+turn))+
				flutter*(2.5+signal.Sine(a+turn)+0.6*signal.Sine(b-turn)+8*wander), n)
			if side.wait -= n; side.wait <= 0 {
				// a while of sound, then a shorter one of less
				v := 0.5 + 0.5*w.dice.next()
				if side.drop == 0 {
					side.drop, side.wait = 0.7+0.3*v, int((0.05+0.2*v)*Rate)
				} else {
					side.drop, side.wait = 0, int((0.05+0.35*v)*Rate)
				}
			}
			side.dip += 0.05 * (side.drop*k[4]/100 - side.dip)
			side.level.to((1.35+0.9*age+0.004*k[4])*(1-dip)*(1-0.003*k[3]*(1+signal.Sine(a+turn+0.25))), n)
			side.tint.tune(20*signal.Exp2(4.5*age), 18000*signal.Exp2(-3.5*age-4*dip-0.01*k[2]*(1+signal.Sine(phase+turn+0.25))))
			for i, v := range x {
				side.line.Write(v)
				x[i] = side.tint.process(side.line.Read(side.at.next())) * side.level.next()
			}
		}
		l, r = l[n:], r[n:]
	}
}
