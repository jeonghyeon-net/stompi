package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "ducking", Title: "Ducking Delay", Group: "delay",
		About: "Repeats that step back while you play",
		New:   newDucking, Params: echoKnobs(300, 70, 65, cutKnobs(80, 7000,
			percentKnob("duck", "Duck", 0, 90),
			Param{Name: "threshold", Title: "Threshold", Unit: "dB", Min: -60, Max: 0, Default: -36},
			Param{Name: "release", Title: "Release", Unit: "ms", Min: 20, Max: 2000, Default: 250, Log: true},
		)...)})
}

// ducking keeps its repeats down while someone plays, and lets them rise in the
// gaps.
type ducking struct {
	echo
	cuts  [2]cuts
	lines [2]*signal.Delay
	head  [2]head
	level signal.Envelope
	down  float32 // from 0 to 1
	duck  signal.Smooth
}

func newDucking() Block {
	d := &ducking{lines: [2]*signal.Delay{newLine(1), newLine(1)}}
	d.level.Times(0.001, 0.03)
	return d
}

func (d *ducking) Process(x, p []float32, c *Context) { d.play([][]float32{x}, p, c) }

func (d *ducking) ProcessStereo(l, r, p []float32, c *Context) { d.play([][]float32{l, r}, p, c) }

func (d *ducking) play(sides [][]float32, p []float32, c *Context) {
	l, r := sides[0], sides[len(sides)-1]
	if d.asleep(l, r, p, c) {
		return
	}
	for s := range sides {
		d.head[s].aim(d.time)
		d.cuts[s].tune(p[4], p[5])
	}
	depth := p[6] / 100
	attack, release := float32(1.0/(0.005*Rate)), 1000/(p[8]*Rate)
	for i := range l {
		// all the way down 12 dB above the threshold
		over := min(max((6.0206*signal.Log2(d.level.Next(max(l[i], -l[i], r[i], -r[i])))-p[7])/12, 0), 1)
		if over > d.down {
			d.down += attack * (over - d.down)
		} else {
			d.down += release * (over - d.down)
		}
		duck, back := 1-d.duck.Next(depth)*d.down, d.back()
		dry, wet := d.dry.Next(d.dryTo), d.wet.Next(d.wetTo)
		for s, x := range sides {
			y := d.head[s].read(d.lines[s])
			d.lines[s].Write(signal.Bound(d.cuts[s].cut(x[i] + back*y)))
			d.loud = max(d.loud, y, -y)
			x[i] = dry*x[i] + wet*duck*y
		}
	}
	d.update(len(l))
}
