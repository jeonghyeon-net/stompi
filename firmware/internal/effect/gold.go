package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "gold", Title: "Clear Drive", Group: "drive",
		About: "Adds grit to the clean sound and keeps every note clear",
		New:   newGold,
		Params: []Param{percentKnob("gain", "Gain", 0, 55), {Name: "treble", Title: "Treble", Unit: "dB", Min: -12, Max: 12, Default: 7},
			percentKnob("clean", "Clean", 0, 60), levelParam}})
}

// gold keeps a clean path beside the one that clips: the whole guitar goes
// through untouched, and the mids alone are pushed into a pair of germanium
// diodes and added to it. More gain leans from the one to the other. So it
// thickens a note without taking its attack away.
type gold struct {
	clipping
	low, high   signal.OnePole
	treble      section
	gain, clean signal.Smooth
	bend        signal.Bend
	mids        [4 * MaxFrames]float32
}

func newGold() Block { return &gold{low: pole(350, 4), high: pole(2200, 4)} }

func (g *gold) Process(x, p []float32, _ *Context) {
	g.treble.aim(signal.HighShelf, 1800, 0.7071, p[1])
	gain, clean := turned(p[0], 4, 250), p[2]/100*(1.3-p[0]/100)
	v := g.up(x)
	m := g.mids[:len(v)]
	for i := range x {
		k := g.gain.Next(gain)
		for j := 4 * i; j < 4*i+4; j++ {
			_, y := g.low.Process(v[j])
			y, _ = g.high.Process(y)
			m[j] = k * y
		}
	}
	g.bend.Process(m)
	for i := range x {
		c := g.clean.Next(clean)
		for j := 4 * i; j < 4*i+4; j++ {
			v[j] = 6*c*v[j] + 0.3*m[j]
		}
	}
	g.down(x, v)
	filtered(x, &g.treble)
	g.out(x, p[3]-17)
}
