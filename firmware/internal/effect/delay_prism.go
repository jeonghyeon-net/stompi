package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "prism-delay", Title: "Prism Delay", Group: "delay",
		About: "Lows and highs come back one after another, like a waterfall",
		New:   func() Block { return wide(newPrism()) }, Parameters: echoKnobs(900, 45, 62,
			switchKnob("order", "Order", 0, "lows first", "highs first", "middle first", "shuffled"),
			percentKnob("spread", "Spread", 0, 95),
			Parameter{Name: "focus", Title: "Focus", Min: 0.7, Max: 12, Default: 5, Log: true},
			percentKnob("width", "Width", 0, 40),
		)})
}

const colors = 8

// colorTurns is when each band plays, from the lowest band to the highest, as parts
// of the time.
var colorTurns = [4][colors]float32{
	{0, 1. / 7, 2. / 7, 3. / 7, 4. / 7, 5. / 7, 6. / 7, 1},
	{1, 6. / 7, 5. / 7, 4. / 7, 3. / 7, 2. / 7, 1. / 7, 0},
	{1, 5. / 7, 3. / 7, 1. / 7, 0, 2. / 7, 4. / 7, 6. / 7},
	{3. / 7, 0, 5. / 7, 2. / 7, 1, 1. / 7, 6. / 7, 4. / 7},
}

// prism splits its repeats into bands, two thirds of an octave and more apart, and
// plays each at a time of its own: a chord comes back as a run through its
// overtones.
type prism struct {
	echo
	line  *signal.Delay
	heads [colors]head
	last  head
	bands [colors]signal.StateVariable
	focus tuned
	clean cuts
	width signal.Smooth
	gains [colors]slide
}

// colorOf is the middle of a band in Hz.
func colorOf(band int) float32 { return 110 * hertz(0.72*float32(band)) }

func newPrism() *prism { return &prism{line: newLine(1)} }

func (p *prism) ProcessStereo(left, right, knobs []float32, context *Context) {
	if p.asleep(left, right, knobs, context) {
		return
	}
	p.clean.tune(70, 9000)
	turns, spread := &colorTurns[choice(knobs[4], 4)], 0.96*knobs[5]/100
	quality := p.focus.next(knobs[6])
	for b := range p.bands {
		p.heads[b].aim(p.time * (1 - spread*(1-turns[b])))
		p.bands[b].Tune(colorOf(b), quality)
		// narrow bands hear less, and a guitar has less on top
		p.gains[b].to(0.54*float32(math.Pow(float64(quality), -0.65))*signal.Exp2(0.12*float32(b)), len(left))
	}
	p.last.aim(p.time)
	width := knobs[7] / 100
	for i := range left {
		var middle, side float32
		for b := range p.bands {
			_, band, _ := p.bands[b].Process(p.heads[b].read(p.line))
			band *= p.gains[b].next()
			middle += band
			if b&1 == 0 {
				side += band
			} else {
				side -= band
			}
		}
		p.line.Write(signal.Bound(p.clean.cut(0.5*(left[i]+right[i]) + p.back()*p.last.read(p.line))))
		side *= p.width.Next(width)
		left[i], right[i] = p.mixStereo(left[i], right[i], middle+side, middle-side)
	}
	p.update(len(left))
}
