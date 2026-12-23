package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "transistor-compressor", Title: "Fast Compressor", Group: "dynamics",
		About: "Fast and gritty: it grabs the pick and pumps",
		New:   func() Block { return linked(&transistorCompressor{}) },
		Parameters: []Parameter{
			{Name: "input", Title: "Input", Unit: "dB", Min: 0, Max: 30, Default: 24},
			switchKnob("ratio", "Ratio", 2, "4", "20", "all"),
			{Name: "attack", Title: "Attack", Unit: "ms", Min: 1, Max: 150, Default: 2, Log: true},
			{Name: "release", Title: "Release", Unit: "ms", Min: 10, Max: 5000, Default: 120, Log: true},
			percentKnob("grit", "Grit", 0, 50),
			{Name: "output", Title: "Output", Unit: "dB", Min: -24, Max: 18, Default: 6},
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// transistorRatios are the choices of ratio: the slope, the threshold in dB,
// how hard the output stage is driven, how many times slower the attack is, by how
// many dB a pick presses the rest down, and the level that makes them alike. All of
// them in hold the sound at one level, however loud it comes in, and later, so that it
// ducks after a pick and then blooms.
var transistorRatios = [3]struct{ slope, threshold, drive, lag, press, level float32 }{{0.75, -10, 0.5, 1, 0, 0.2}, {0.97, -28, 6, 1, 0, 1}, {0.93, -22, 40, 2.5, 10, 0.83}}

// transistorCompressor is a compressor with a fixed threshold that the input is
// pushed into, quick enough to bend single waves, whose transistor adds grit,
// most of all to the bite of the strings, the more it turns down. However dirty, it
// stays as loud. The slower its attack, the longer a pick stands out.
type transistorCompressor struct {
	cut                                   detector
	pump                                  pump
	player                                player
	input, slope, threshold, output, dirt ease
	blend                                 ease
	drives, outputs, blends               [MaxFrames]float32
	over                                  [2]signal.Twice
	bend                                  [2]signal.Bend
	dry, wet                              [2 * MaxFrames]float32
	bite, fizz                            [2]signal.OnePole
}

func (f *transistorCompressor) gains(gains, left, right, knobs []float32) {
	ratio := transistorRatios[choice(knobs[1], len(transistorRatios))]
	attack, release := pace(ratio.lag*knobs[2]), pace(knobs[3])
	press := ratio.press * knobs[0] * knobs[0] / (24 * 24) * (1 + 0.05*signal.Log2(knobs[3]/120))
	output, late, short := ratio.level*signal.Gain(knobs[5]), signal.Log2(knobs[2]), pace(min(24+4*knobs[2], 75))
	for i := range gains {
		input := f.input.next(knobs[0])
		over := decibels(louder(left[i], right[i])) + input - f.threshold.next(ratio.threshold)
		cut := f.cut.next(overshoot(over, f.slope.next(ratio.slope), 4), attack, release)
		gains[i] = fromDecibels(input - cut)
		f.drives[i] = 1 + f.dirt.next(knobs[4]*knobs[4]*knobs[4]/1e6*ratio.drive)*(0.5+0.15*min(cut, 45))
		open, pressed := f.pump.next(left[i], right[i], short, release)
		f.outputs[i] = f.output.next(output) * fromDecibels(2.9*late*open-press*pressed*(1-open))
		f.blends[i] = f.blend.next(knobs[6]/100) * f.player.next(left[i], right[i])
	}
}

func (f *transistorCompressor) voice(side int, samples, gains, _ []float32) {
	bite, dry, wet := &f.bite[side], f.dry[:2*len(samples)], f.wet[:2*len(samples)]
	bite.Tune(2500 / 2) // at twice the rate
	fizz := &f.fizz[side]
	fizz.Tune((20000 - 375*f.dirt.Value) / 2)
	f.over[side].Up(dry, samples)
	for i := range samples {
		drive := f.drives[i]
		much := 1 - 1/drive
		in, edge := gains[i]*drive, 5*much*much/(1+0.01*drive)
		for j := 2 * i; j < 2*i+2; j++ {
			loud := dry[j] * in
			_, high := bite.Process(loud)
			wet[j] = loud + edge*high
		}
	}
	f.bend[side].Process(wet)
	for i := range samples {
		straight, part := 1.15*f.drives[i]-0.15, f.blends[i]
		// what is bent flat gets no louder with more drive
		out := f.outputs[i] * float32(math.Sqrt(float64(1/(straight*straight)+0.05*0.05)))
		for j := 2 * i; j < 2*i+2; j++ {
			bent, _ := fizz.Process(wet[j])
			dry[j] = blend(dry[j], 0.7*roof(1.4*bent*out), part)
		}
	}
	f.over[side].Down(samples, dry)
}
