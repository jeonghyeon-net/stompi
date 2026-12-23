package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "dream", Title: "Dream Delay", Group: "delay",
		About: "Repeats without edges that swim and blur into a cloud",
		New:   func() Block { return wide(newDream()) }, Parameters: echoKnobs(620, 70, 60, cutKnobs(150, 3500,
			percentKnob("diffusion", "Diffusion", 0, 85),
			sweepRate(0.05, 6, 0.4),
			percentKnob("depth", "Depth", 0, 60),
		)...)})
}

// dream is a delay for each side whose repeats swim, against each other, and
// smear a little more each time, in Schroeder's allpass filters.
type dream struct {
	echo
	cuts       [2]cuts
	lines      [2]*signal.Delay
	reel       reel
	blur       [2][smears]*signal.Line
	most       signal.Smooth
	depth      signal.Smooth
	sway       signal.Smooth
	oscillator oscillator
	haze       [2]signal.StateVariable
}

const smears = 5

func newDream() *dream {
	dream := &dream{lines: [2]*signal.Delay{newLine(1), newLine(1)}, oscillator: newOscillator(0.4)}
	for i, milliseconds := range [2][smears]float32{{23.9, 47.3, 83.9, 113.3, 151.9}, {21.7, 53.3, 79.1, 121.7, 143.3}} {
		for j, v := range milliseconds {
			dream.blur[i][j] = signal.NewLine(int(v * Rate / 1000))
		}
	}
	return dream
}

func (d *dream) smear(side int, sample, gain float32) float32 {
	for _, line := range d.blur[side] {
		sample = allpass(line, sample, gain)
	}
	return sample
}

// allpass is Schroeder's, around a line.
func allpass(line *signal.Line, sample, gain float32) float32 {
	old := line.Peek()
	v := sample - gain*old
	line.Process(v)
	return old + gain*v
}

func (d *dream) ProcessStereo(left, right, knobs []float32, context *Context) {
	if d.asleep(left, right, knobs, context) {
		return
	}
	d.cuts[0].tune(knobs[4], knobs[5])
	d.cuts[1].tune(knobs[4], knobs[5])
	most, depth := 0.85*knobs[6]/100, knobs[8]*knobs[8]/10000
	sway := depth * min(0.2*d.time, 0.01*Rate/max(knobs[7], 0.5))
	for i := range left {
		at := d.reel.next(d.time, 0.2)
		sway, deep := follow(&d.sway, sway), d.depth.Next(depth)
		phase := d.oscillator.next(knobs[7])
		waves := [2]float32{signal.Sine(phase), signal.Sine(phase + 0.2)}
		wetLeft, wetRight := ago(d.lines[0], at+sway*(1+waves[0])), ago(d.lines[1], at+sway*(1+waves[1]))
		g, back := d.most.Next(most), d.back()
		wetLeft, wetRight = d.smear(0, wetLeft, g), d.smear(1, wetRight, g)
		if i%16 == 0 {
			for s := range d.haze {
				d.haze[s].Tune(min(1.5*d.cuts[0].most.frequency*signal.Exp2(-2.4*deep*(1+waves[s])), 16000), 0.8)
			}
		}
		wetLeft, _, _ = d.haze[0].Process(wetLeft)
		wetRight, _, _ = d.haze[1].Process(wetRight)
		// a third of each side crosses over
		d.lines[0].Write(signal.Bound(d.cuts[0].cut(left[i] + back*(0.67*wetLeft+0.33*wetRight))))
		d.lines[1].Write(signal.Bound(d.cuts[1].cut(right[i] + back*(0.67*wetRight+0.33*wetLeft))))
		left[i], right[i] = d.mixStereo(left[i], right[i], wetLeft, wetRight)
	}
	d.update(len(left))
}
