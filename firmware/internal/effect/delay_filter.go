package effect

import (
	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "filter-delay", Title: "Filter Delay", Group: "delay",
		About: "Repeats through a filter that sweeps",
		New:   newFilterDelay, Parameters: echoKnobs(350, 70, 50,
			switchKnob("filter", "Filter", 0, "low pass", "band pass", "high pass"),
			Parameter{Name: "frequency", Title: "Frequency", Unit: "Hz", Min: 150, Max: 6000, Default: 900, Log: true},
			Parameter{Name: "resonance", Title: "Resonance", Min: 0.7, Max: 12, Default: 4, Log: true},
			Parameter{Name: "sweep", Title: "Sweep", Unit: "octaves", Max: 3, Default: 1.5},
			sweepRate(0.05, 8, 0.5),
		)})
}

// filterDelay sends its repeats through a resonant filter that sweeps, again
// and again.
type filterDelay struct {
	echo
	line                      *signal.Delay
	head                      head
	filter, out               signal.StateVariable // one in the loop, one after it
	oscillator                oscillator
	kind                      [3]signal.Smooth
	frequency, quality, sweep signal.Smooth
}

func newFilterDelay() Block {
	return &filterDelay{line: newLine(1), oscillator: newOscillator(0.5), frequency: signal.Smooth{Value: 9.8}, quality: signal.Smooth{Value: 1}}
}

func (f *filterDelay) Process(samples, knobs []float32, context *Context) {
	if f.asleep(samples, samples, knobs, context) {
		return
	}
	f.head.aim(f.time)
	var kind [3]float32
	kind[choice(knobs[4], 3)] = 1
	aim := signal.Log2(knobs[5])
	for i, in := range samples {
		sweep := f.sweep.Next(knobs[7]) * signal.Sine(f.oscillator.next(knobs[8]))
		quality := f.quality.Next(knobs[6])
		loop := 0.7 + 0.15*(quality-0.7)
		if now := f.frequency.Next(aim) + sweep; i%8 == 0 {
			tuned := min(max(signal.Exp2(now), 60), 12000)
			f.filter.Tune(tuned, loop)
			f.out.Tune(tuned, quality/loop)
		}
		output := f.head.read(f.line)
		var kinds [3]float32
		for j := range kinds {
			kinds[j] = f.kind[j].Next(kind[j])
		}
		// in the loop the peak of the filter comes down from its resonance to 1
		low, band, high := f.filter.Process(in + f.back()*output)
		f.line.Write(signal.Bound((kinds[0]*low + kinds[1]*band + kinds[2]*high) / max(loop, 1)))
		low, band, high = f.out.Process(output)
		samples[i] = f.mix(in, kinds[0]*low+kinds[1]*band+kinds[2]*high)
	}
	f.update(len(samples))
}
