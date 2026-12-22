package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "acoustic", Title: "Acoustic", Group: "filter",
		About: "Gives an electric the body of an acoustic",
		New:   func() Block { return newAcoustic() },
		Params: []Param{
			percentKnob("body", "Body", 0, 75),
			{Name: "size", Title: "Size", Unit: "%", Min: 40, Max: 200, Default: 100, Log: true},
			percentKnob("scoop", "Scoop", 0, 70),
			{Name: "top", Title: "Top", Unit: "dB", Min: -6, Max: 18, Default: 9},
			percentKnob("enhance", "Enhance", 0, 50),
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// woods are the resonances of a guitar's body: the air in it, the top, the
// back, and higher plates, by frequency, sharpness and level.
var woods = [5]struct{ hz, q, level float32 }{{102, 9, 1.0}, {196, 12, 1.1}, {260, 12, -0.7}, {410, 14, 0.7}, {620, 10, -0.5}}

// acoustic takes the thick middle that a pickup gives an electric guitar
// away and adds what it lacks: a wooden body, a glassy top, and the highs of
// a fresh string, which it makes from the ones below them, most of all as the
// string is plucked.
type acoustic struct {
	follower
	slow                           signal.Envelope
	sides                          [2]acousticSide
	size                           glide
	length                         float32 // of the body, against a common one
	body, scoop, top, enhance, wet signal.Smooth
	enhanced, wets                 [MaxFrames]float32
}

type acousticSide struct {
	wood        [len(woods)]signal.StateVariable
	middle      signal.StateVariable
	air, bright signal.OnePole
	over        signal.Twice
	doubled     [2 * MaxFrames]float32
	mixed, high [MaxFrames]float32
	line        *signal.Delay
}

func newAcoustic() *acoustic {
	a := &acoustic{follower: newFollower(), body: signal.Smooth{Value: 0.75}, scoop: signal.Smooth{Value: 0.7},
		top: signal.Smooth{Value: 1.8}, enhance: signal.Smooth{Value: 0.5}, wet: signal.Smooth{Value: 1}}
	a.times(1, 60)
	a.slow.Times(0.03, 0.06)
	for i := range a.sides {
		s := &a.sides[i]
		s.middle.Tune(900, 0.6)
		s.bright.Tune(2500)
		s.air.Tune(4000)
		s.line = signal.NewDelay(Rate / 100)
	}
	return a
}

func (a *acoustic) Process(x, p []float32, c *Context)          { a.play([][]float32{x}, p) }
func (a *acoustic) ProcessStereo(l, r, p []float32, c *Context) { a.play([][]float32{l, r}, p) }

func (a *acoustic) tune() {
	for i := range a.sides {
		for j, w := range woods {
			a.sides[i].wood[j].Tune(w.hz/a.size.hz(), w.q)
		}
	}
}

func (a *acoustic) play(sides [][]float32, p []float32) {
	if a.size.aim(p[1] / 100) {
		a.length = p[1] / 100
		a.tune()
	}
	top := signal.Gain(p[3]) - 1
	for i := range sides[0] {
		if a.size.next() {
			a.tune()
		}
		a.length += 0.001 * (p[1]/100 - a.length)
		heard := center(sides, i)
		level := a.next(heard)
		pluck := max(level-a.slow.Next(heard), 0) / (level + 0.001)
		body, scoop, bright := a.body.Next(p[0]/100), a.scoop.Next(p[2]/100), a.top.Next(top)
		enhance, wet := a.enhance.Next(p[4]/100)*(4+6*pluck), a.wet.Next(p[5]/100)
		for j, x := range sides {
			s := &a.sides[j]
			s.line.Write(x[i])
			// the walls send some back
			wood := 0.4*s.line.Read(61*a.length) - 0.3*s.line.Read(103*a.length) + 0.25*s.line.Read(167*a.length)
			for k, w := range woods {
				_, band, _ := s.wood[k].Process(x[i])
				wood += w.level * band / 6
			}
			y := x[i] + 4.5*body*wood
			_, middle, _ := s.middle.Process(y)
			y -= 1.55 * scoop * middle
			_, high := s.bright.Process(y)
			s.mixed[i], s.high[i] = 0.25*(y+bright*high), high
		}
		a.enhanced[i], a.wets[i] = 0.25*enhance, wet
	}
	for j, x := range sides {
		s := &a.sides[j]
		// the size of a wave has twice its pitch
		air, doubled := s.high[:len(x)], s.doubled[:2*len(x)]
		s.over.Up(doubled, air)
		for i, v := range doubled {
			doubled[i] = max(v, 0)
		}
		s.over.Down(air, doubled)
		s.air.HighPass(air)
		for i := range x {
			x[i] = blend(x[i], s.mixed[i]+a.enhanced[i]*air[i], a.wets[i])
		}
	}
}
