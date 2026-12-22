package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "optical-compressor", Title: "Optical Compressor", Group: "dynamics",
		About: "Slow and smooth, levels without being heard",
		New:   func() Block { return linked(&opto{}) },
		Params: []Param{
			percentKnob("reduction", "Peak reduction", 0, 60),
			switchKnob("mode", "Mode", 0, "compress", "limit"),
			percentKnob("emphasis", "Emphasis", 0, 0),
			percentKnob("warmth", "Warmth", 0, 50),
			{Name: "gain", Title: "Gain", Unit: "dB", Min: 0, Max: 30, Default: 12},
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// opto levels the sound as a lamp that shines on a photo resistor does. The
// cell lets go of half its cut in some 60 ms, and of the rest over seconds,
// the slower the longer it was lit. It hears its own output, so its ratio
// rises gently with the level. A tube stage with more second harmonic than
// third follows.
type opto struct {
	low                          [2]signal.OnePole
	lit                          float32 // what the lamp asks for, in dB
	fast, slow                   float32 // the two parts of the cut, in dB
	threshold, slope             ease
	emphasis, drive, gain, blend ease
	drives, blends               [MaxFrames]float32
	doubled                      [2 * MaxFrames]float32
	tube                         [2]struct {
		over signal.Twice
		dc   signal.OffsetBlocker
		top  signal.OnePole
	}
}

func (o *opto) gains(g, l, r, p []float32) {
	slope := float32(2.5)
	if choice(p[1], 2) == 1 {
		slope = 12
	}
	attack, release, charge := pace(8), pace(60), pace(250)
	gain := signal.Gain(p[4])
	o.low[0].Tune(1000)
	o.low[1].Tune(1000)
	for i := range g {
		a, _ := o.low[0].Process(l[i])
		b, _ := o.low[1].Process(r[i])
		e := o.emphasis.next(p[2] / 100)
		heard := decibels(louder(l[i]+e*(2*l[i]-3*a), r[i]+e*(2*r[i]-3*b))) - 0.5*(o.fast+o.slow)
		lit := max(o.slope.next(slope)*(heard-o.threshold.next(-10-0.5*p[0])), 0)
		o.lit = max(lit, o.lit+release*(lit-o.lit))
		o.fast += attack * (o.lit - o.fast)
		if o.lit > o.slow {
			o.slow += charge * (o.lit - o.slow)
		} else {
			o.slow += (o.lit - o.slow) / (Rate * (0.5 + 0.1*o.slow))
		}
		g[i] = fromDecibels(-0.5*(o.fast+o.slow)) * o.gain.next(gain)
		o.drives[i], o.blends[i] = o.drive.next(p[3]/100), o.blend.next(p[5]/100)
	}
}

func (o *opto) voice(side int, x, g, _ []float32) {
	t := &o.tube[side]
	t.top.Tune(1800)
	// blended at twice the rate, where the dry sound is as late as the wet
	t.over.Up(o.doubled[:], x)
	for i := range x {
		w, m := o.drives[i], o.blends[i]
		drive := 1 + 12*w
		in, out := g[i]*drive, 1/(1+6*w)
		pair := o.doubled[2*i : 2*i+2]
		for j, dry := range pair {
			pair[j] = blend(dry, glow(dry*in)*out, m)
		}
	}
	t.over.Down(x, o.doubled[:])
	for i, y := range x {
		low, high := t.top.Process(t.dc.Process(y))
		x[i] = low + (1-0.9*o.drives[i]*o.blends[i])*high
	}
}

// glow bends the top of a wave sooner than its bottom, with a slope of 1 at 0.
func glow(x float32) float32 {
	const bias, rest = 0.5, 0.46211716 // tanh of the bias
	return (signal.Tanh(x+bias) - rest) / (1 - rest*rest)
}
