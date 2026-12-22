package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "dream", Title: "Dream Delay", Group: "delay",
		About: "Repeats that blur into a soft cloud",
		New:   func() Block { return wide(newDream()) }, Params: echoKnobs(520, 65, 60, cutKnobs(150, 4500,
			percentKnob("diffusion", "Diffusion", 0, 70),
			sweepRate(0.05, 6, 0.4),
			percentKnob("depth", "Depth", 0, 60),
		)...)})
}

// dream is a delay for each side whose repeats swim, against each other, and
// smear a little more each time, in Schroeder's allpass filters.
type dream struct {
	echo
	cuts  [2]cuts
	lines [2]*signal.Delay
	reel  reel
	blur  [2][smears]*signal.Line
	most  signal.Smooth
	depth signal.Smooth
	sway  signal.Smooth
	lfo   lfo
	haze  [2]signal.StateVariable
}

const smears = 4

func newDream() *dream {
	d := &dream{lines: [2]*signal.Delay{newLine(1), newLine(1)}, lfo: newLFO(0.4)}
	for i, ms := range [2][smears]float32{{17.3, 35.9, 61.7, 97.1}, {19.1, 31.3, 67.9, 89.3}} {
		for j, v := range ms {
			d.blur[i][j] = signal.NewLine(int(v * Rate / 1000))
		}
	}
	return d
}

func (d *dream) smear(side int, x, g float32) float32 {
	for _, b := range d.blur[side] {
		x = allpass(b, x, g)
	}
	return x
}

// allpass is Schroeder's, around a line.
func allpass(b *signal.Line, x, g float32) float32 {
	old := b.Peek()
	v := x - g*old
	b.Process(v)
	return old + g*v
}

func (d *dream) ProcessStereo(l, r, p []float32, c *Context) {
	if d.asleep(l, r, p, c) {
		return
	}
	d.cuts[0].tune(p[4], p[5])
	d.cuts[1].tune(p[4], p[5])
	most, depth := 0.78*p[6]/100, p[8]/100
	sway := depth * min(0.2*d.time, 0.01*Rate/max(p[7], 0.5))
	for i := range l {
		at := d.reel.next(d.time)
		sway, deep := follow(&d.sway, sway), d.depth.Next(depth)
		phase := d.lfo.next(p[7])
		waves := [2]float32{signal.Sine(phase), signal.Sine(phase + 0.2)}
		left, right := ago(d.lines[0], at+sway*(1+waves[0])), ago(d.lines[1], at+sway*(1+waves[1]))
		g, back := d.most.Next(most), d.back()
		left, right = d.smear(0, left, g), d.smear(1, right, g)
		if i%16 == 0 {
			for s := range d.haze {
				d.haze[s].Tune(min(1.5*d.cuts[0].most.hz*signal.Exp2(-2.4*deep*(1+waves[s])), 16000), 0.8)
			}
		}
		left, _, _ = d.haze[0].Process(left)
		right, _, _ = d.haze[1].Process(right)
		// a third of each side crosses over
		d.lines[0].Write(signal.Bound(d.cuts[0].cut(l[i] + back*(0.67*left+0.33*right))))
		d.lines[1].Write(signal.Bound(d.cuts[1].cut(r[i] + back*(0.67*right+0.33*left))))
		l[i], r[i] = d.mix2(l[i], r[i], left, right)
	}
	d.update(len(l))
}
