package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "transistor-compressor", Title: "Fast Compressor", Group: "dynamics",
		About: "Fast and gritty: it grabs the pick and pumps",
		New:   func() Block { return linked(&transistorCompressor{}) },
		Parameters: []Parameter{
			{Name: "input", Title: "Input", Unit: "dB", Min: 0, Max: 48, Default: 20},
			switchKnob("ratio", "Ratio", 2, "4", "20", "all"),
			{Name: "attack", Title: "Attack", Unit: "ms", Min: 0.2, Max: 80, Default: 3, Log: true},
			{Name: "release", Title: "Release", Unit: "ms", Min: 20, Max: 2000, Default: 80, Log: true},
			percentKnob("grit", "Grit", 0, 65),
			{Name: "output", Title: "Output", Unit: "dB", Min: -36, Max: 12, Default: -6},
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// transistorRatios are the choices of ratio: the slope, the threshold in dB,
// and how hard the output stage is driven. With all of them in, the louder it
// gets the more it turns down, so the sound ducks after a pick and then blooms.
var transistorRatios = [3]struct{ slope, threshold, drive float32 }{{0.75, -28, 0.8}, {0.97, -26, 24}, {1.8, -26, 6}}

// transistorCompressor is a compressor with a fixed threshold that the input is
// pushed into, quick enough to bend single waves, whose transistor adds grit
// the more it turns down.
type transistorCompressor struct {
	cut                                   detector
	input, slope, threshold, output, dirt ease
	blend                                 ease
	drives, outputs, blends               [MaxFrames]float32
	over                                  [2]signal.Twice
	doubled                               [2 * MaxFrames]float32
	bite                                  [2]signal.OnePole
}

func (f *transistorCompressor) gains(gains, left, right, knobs []float32) {
	ratio := transistorRatios[choice(knobs[1], len(transistorRatios))]
	attack, release := pace(knobs[2]), pace(knobs[3])
	output := signal.Gain(knobs[5])
	for i := range gains {
		input := f.input.next(knobs[0])
		over := decibels(louder(left[i], right[i])) + input - f.threshold.next(ratio.threshold)
		cut := f.cut.next(overshoot(over, f.slope.next(ratio.slope), 4), attack, release)
		gains[i] = fromDecibels(input - cut)
		f.drives[i] = 1 + f.dirt.next(knobs[4]*knobs[4]*knobs[4]/1e6*ratio.drive)*(0.5+0.15*min(cut, 30))
		f.outputs[i], f.blends[i] = f.output.next(output), f.blend.next(knobs[6]/100)
	}
}

func (f *transistorCompressor) voice(side int, samples, gains, _ []float32) {
	over, bite := &f.over[side], &f.bite[side]
	bite.Tune(2500 / 2) // at twice the rate
	over.Up(f.doubled[:], samples)
	for i := range samples {
		drive := f.drives[i]
		in, out := gains[i]*drive, f.outputs[i]*(1+0.02*(drive-1))*2/(1+drive)
		pair := f.doubled[2*i : 2*i+2]
		for j, dry := range pair {
			low, high := bite.Process(dry * in)
			pair[j] = blend(dry, signal.Tanh(low+3.5*high)*out, f.blends[i])
		}
	}
	over.Down(samples, f.doubled[:])
}
