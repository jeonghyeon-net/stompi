package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "transistor-compressor", Title: "Fast Compressor", Group: "dynamics",
		About: "Fast and gritty: it grabs the pick and pumps",
		New:   func() Block { return linked(&transistorCompressor{}) },
		Parameters: []Parameter{
			{Name: "input", Title: "Input", Unit: "dB", Min: 0, Max: 40, Default: 24},
			switchKnob("ratio", "Ratio", 2, "4", "20", "all"),
			{Name: "attack", Title: "Attack", Unit: "ms", Min: 0.2, Max: 150, Default: 1, Log: true},
			{Name: "release", Title: "Release", Unit: "ms", Min: 20, Max: 5000, Default: 120, Log: true},
			percentKnob("grit", "Grit", 0, 52),
			{Name: "output", Title: "Output", Unit: "dB", Min: -24, Max: 18, Default: 6},
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// transistorRatios are the choices of ratio: the slope, the threshold in dB,
// how hard the output stage is driven, and how many times slower the attack is.
// With all of them in, the louder it gets the more it turns down, and later, so
// the sound ducks after a pick and then blooms.
var transistorRatios = [3]struct{ slope, threshold, drive, lag float32 }{{0.75, -10, 1.5, 1}, {0.97, -26, 14, 1}, {1.3, -18, 40, 5}}

// transistorCompressor is a compressor with a fixed threshold that the input is
// pushed into, quick enough to bend single waves, whose transistor adds grit,
// most of all to the bite of the strings, the more it turns down.
type transistorCompressor struct {
	cut                                   detector
	peak, playing                         float32
	input, slope, threshold, output, dirt ease
	blend                                 ease
	drives, outputs, blends               [MaxFrames]float32
	over                                  [2]signal.Twice
	bend                                  [2]signal.Bend
	dry, wet                              [2 * MaxFrames]float32
	bite                                  [2]signal.OnePole
}

func (f *transistorCompressor) gains(gains, left, right, knobs []float32) {
	ratio := transistorRatios[choice(knobs[1], len(transistorRatios))]
	attack, release := pace(ratio.lag*knobs[2]), pace(knobs[3])
	output, hold := signal.Gain(knobs[5]), pace(100)
	for i := range gains {
		loud := louder(left[i], right[i])
		if f.peak = max(loud, f.peak-hold*f.peak); i%slab == 0 {
			f.playing = awake(decibels(f.peak))
		}
		input := f.input.next(knobs[0] * f.playing * f.playing)
		over := decibels(loud) + input - f.threshold.next(ratio.threshold)
		cut := f.cut.next(overshoot(over, f.slope.next(ratio.slope), 4), attack, release)
		gains[i] = fromDecibels(input - cut)
		f.drives[i] = 1 + f.dirt.next(knobs[4]*knobs[4]*knobs[4]/1e6*ratio.drive)*(0.5+0.15*min(cut, 30))
		f.outputs[i], f.blends[i] = f.output.next(output), f.blend.next(knobs[6]/100)
	}
}

func (f *transistorCompressor) voice(side int, samples, gains, _ []float32) {
	bite, dry, wet := &f.bite[side], f.dry[:2*len(samples)], f.wet[:2*len(samples)]
	bite.Tune(2500 / 2) // at twice the rate
	f.over[side].Up(dry, samples)
	for i := range samples {
		drive := f.drives[i]
		much := 1 - 1/drive
		in, edge := gains[i]*drive, 5*much*much
		for j := 2 * i; j < 2*i+2; j++ {
			loud := dry[j] * in
			_, high := bite.Process(loud)
			wet[j] = loud + edge*high
		}
	}
	f.bend[side].Process(wet)
	for i := range samples {
		out, part := f.outputs[i]/(0.25+0.75*f.drives[i]), f.blends[i]
		for j := 2 * i; j < 2*i+2; j++ {
			dry[j] = blend(dry[j], wet[j]*out, part)
		}
	}
	f.over[side].Down(samples, dry)
}
