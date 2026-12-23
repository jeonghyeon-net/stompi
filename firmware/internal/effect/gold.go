package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "gold", Title: "Clear Drive", Group: "drive",
		About: "Adds some grit and keeps every note clear",
		New:   newGold,
		Parameters: []Parameter{percentKnob("gain", "Gain", 0, 80), {Name: "treble", Title: "Treble", Unit: "dB", Min: -12, Max: 12, Default: 2},
			percentKnob("clean", "Clean", 0, 42), levelParameter}})
}

// gold keeps a clean path beside the one that clips: the whole guitar goes
// through untouched, and the middles alone are pushed into a pair of germanium
// diodes and added to it. Clean leans from the one to the other. So a note keeps
// its lows, its attack and its air, with a growl under it.
type gold struct {
	clipping
	low, high   signal.OnePole
	dull        signal.OnePole
	treble      section
	gain, clean signal.Smooth
	bend, rail  signal.Bend
	middles     [4 * MaxFrames]float32
}

func newGold() Block { return &gold{low: pole(900, 4), high: pole(3000, 4), dull: pole(7000, 4)} }

func (g *gold) Process(samples, knobs []float32, _ *Context) {
	g.treble.aim(signal.HighShelf, 1800, 0.7071, knobs[1])
	gain, clean := turned(knobs[0], 3, 400), knobs[2]/100
	values := g.up(samples)
	middles := g.middles[:len(values)]
	for i := range samples {
		k := g.gain.Next(gain)
		for j := 4 * i; j < 4*i+4; j++ {
			_, y := g.low.Process(values[j])
			y, _ = g.high.Process(y)
			middles[j] = k * y
		}
	}
	g.bend.Process(middles)
	g.dull.LowPass(middles)
	for i := range samples {
		c := g.clean.Next(clean)
		for j := 4 * i; j < 4*i+4; j++ {
			values[j] = 2.3*c*values[j] + 0.15*(1-c)*middles[j]
		}
	}
	g.rail.Process(values)
	g.down(samples, values)
	filtered(samples, &g.treble)
	g.out(samples, knobs[3]-4-0.1*(knobs[1]-4))
}
