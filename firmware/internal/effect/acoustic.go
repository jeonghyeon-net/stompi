package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "acoustic", Title: "Acoustic", Group: "filter",
		About: "Gives an electric the body of an acoustic",
		New:   func() Block { return newAcoustic() },
		Parameters: []Parameter{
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
var woods = [5]struct{ frequency, quality, level float32 }{{102, 9, 1.0}, {196, 12, 1.1}, {260, 12, -0.7}, {410, 14, 0.7}, {620, 10, -0.5}}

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
	acoustic := &acoustic{follower: newFollower(), body: signal.Smooth{Value: 0.75}, scoop: signal.Smooth{Value: 0.7},
		top: signal.Smooth{Value: 1.8}, enhance: signal.Smooth{Value: 0.5}, wet: signal.Smooth{Value: 1}}
	acoustic.times(1, 60)
	acoustic.slow.Times(0.03, 0.06)
	for i := range acoustic.sides {
		acousticSide := &acoustic.sides[i]
		acousticSide.middle.Tune(900, 0.6)
		acousticSide.bright.Tune(2500)
		acousticSide.air.Tune(4000)
		acousticSide.line = signal.NewDelay(Rate / 100)
	}
	return acoustic
}

func (a *acoustic) Process(samples, knobs []float32, context *Context) {
	a.play([][]float32{samples}, knobs)
}
func (a *acoustic) ProcessStereo(left, right, knobs []float32, context *Context) {
	a.play([][]float32{left, right}, knobs)
}

func (a *acoustic) tune() {
	for i := range a.sides {
		for j, wood := range woods {
			a.sides[i].wood[j].Tune(wood.frequency/a.size.frequency(), wood.quality)
		}
	}
}

func (a *acoustic) play(sides [][]float32, knobs []float32) {
	if a.size.aim(knobs[1] / 100) {
		a.length = knobs[1] / 100
		a.tune()
	}
	top := signal.Gain(knobs[3]) - 1
	for i := range sides[0] {
		if a.size.next() {
			a.tune()
		}
		a.length += 0.001 * (knobs[1]/100 - a.length)
		heard := center(sides, i)
		level := a.next(heard)
		pluck := max(level-a.slow.Next(heard), 0) / (level + 0.001)
		body, scoop, bright := a.body.Next(knobs[0]/100), a.scoop.Next(knobs[2]/100), a.top.Next(top)
		enhance, wet := a.enhance.Next(knobs[4]/100)*(4+6*pluck), a.wet.Next(knobs[5]/100)
		for j, samples := range sides {
			acousticSide := &a.sides[j]
			acousticSide.line.Write(samples[i])
			// the walls send some back
			echoes := 0.4*acousticSide.line.Read(61*a.length) - 0.3*acousticSide.line.Read(103*a.length) + 0.25*acousticSide.line.Read(167*a.length)
			for k, wood := range woods {
				_, band, _ := acousticSide.wood[k].Process(samples[i])
				echoes += wood.level * band / 6
			}
			y := samples[i] + 4.5*body*echoes
			_, middle, _ := acousticSide.middle.Process(y)
			y -= 1.55 * scoop * middle
			_, high := acousticSide.bright.Process(y)
			acousticSide.mixed[i], acousticSide.high[i] = 0.25*(y+bright*high), high
		}
		a.enhanced[i], a.wets[i] = 0.25*enhance, wet
	}
	for j, samples := range sides {
		acousticSide := &a.sides[j]
		// the size of a wave has twice its pitch
		air, doubled := acousticSide.high[:len(samples)], acousticSide.doubled[:2*len(samples)]
		acousticSide.over.Up(doubled, air)
		for i, v := range doubled {
			doubled[i] = max(v, 0)
		}
		acousticSide.over.Down(air, doubled)
		acousticSide.air.HighPass(air)
		for i := range samples {
			samples[i] = blend(samples[i], acousticSide.mixed[i]+a.enhanced[i]*air[i], a.wets[i])
		}
	}
}
