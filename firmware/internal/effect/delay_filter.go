package effect

import (
	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "filter-delay", Title: "Filter Delay", Group: "delay",
		About: "Repeats through a filter that sweeps",
		New:   newFilterDelay, Params: echoKnobs(350, 70, 50,
			switchKnob("filter", "Filter", 0, "low pass", "band pass", "high pass"),
			Param{Name: "frequency", Title: "Frequency", Unit: "Hz", Min: 150, Max: 6000, Default: 900, Log: true},
			Param{Name: "resonance", Title: "Resonance", Min: 0.7, Max: 12, Default: 4, Log: true},
			Param{Name: "sweep", Title: "Sweep", Unit: "octaves", Max: 3, Default: 1.5},
			sweepRate(0.05, 8, 0.5),
		)})
}

// filterDelay sends its repeats through a resonant filter that sweeps, again
// and again.
type filterDelay struct {
	echo
	line         *signal.Delay
	head         head
	svf, out     signal.StateVariable // one in the loop, one after it
	lfo          lfo
	kind         [3]signal.Smooth
	hz, q, sweep signal.Smooth
}

func newFilterDelay() Block {
	return &filterDelay{line: newLine(1), lfo: newLFO(0.5), hz: signal.Smooth{Value: 9.8}, q: signal.Smooth{Value: 1}}
}

func (f *filterDelay) Process(x, p []float32, c *Context) {
	if f.asleep(x, x, p, c) {
		return
	}
	f.head.aim(f.time)
	var kind [3]float32
	kind[choice(p[4], 3)] = 1
	hz := signal.Log2(p[5])
	for i, in := range x {
		sweep := f.sweep.Next(p[7]) * signal.Sine(f.lfo.next(p[8]))
		q := f.q.Next(p[6])
		loop := 0.7 + 0.15*(q-0.7)
		if hz := f.hz.Next(hz) + sweep; i%8 == 0 {
			hz := min(max(signal.Exp2(hz), 60), 12000)
			f.svf.Tune(hz, loop)
			f.out.Tune(hz, q/loop)
		}
		y := f.head.read(f.line)
		var k [3]float32
		for j := range k {
			k[j] = f.kind[j].Next(kind[j])
		}
		// in the loop the peak of the filter comes down from its resonance to 1
		low, band, high := f.svf.Process(in + f.back()*y)
		f.line.Write(signal.Bound((k[0]*low + k[1]*band + k[2]*high) / max(loop, 1)))
		low, band, high = f.out.Process(y)
		x[i] = f.mix(in, k[0]*low+k[1]*band+k[2]*high)
	}
	f.update(len(x))
}
