package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "optical-compressor", Title: "Optical Compressor", Group: "dynamics",
		About: "Slow and smooth, levels without being heard",
		New:   func() Block { return linked(&opticalCompressor{}) },
		Parameters: []Parameter{
			percentKnob("reduction", "Peak reduction", 0, 40),
			switchKnob("mode", "Mode", 0, "compress", "limit"),
			percentKnob("emphasis", "Emphasis", 0, 0),
			percentKnob("warmth", "Warmth", 0, 15),
			{Name: "gain", Title: "Gain", Unit: "dB", Min: 0, Max: 24, Default: 7},
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// opticalCompressor levels the sound as a lamp that shines on a photo resistor
// does. The cell lets go of half its cut in some 60 ms, and of the rest over
// seconds, the slower the longer it was lit. It hears its own output, so its
// ratio rises gently with the level. A tube stage with more second harmonic
// than third follows.
type opticalCompressor struct {
	low                          [2]signal.OnePole
	lit                          float32 // what the lamp asks for, in dB
	fast, slow                   float32 // the two parts of the cut, in dB
	threshold, slope             ease
	emphasis, drive, gain, blend ease
	drives, blends               [MaxFrames]float32
	doubled                      [2 * MaxFrames]float32
	tube                         [2]struct {
		over   signal.Twice
		offset signal.OffsetBlocker
		top    signal.OnePole
	}
}

func (o *opticalCompressor) gains(gains, left, right, knobs []float32) {
	slope, threshold := float32(1.6), -15-0.4*knobs[0]
	if choice(knobs[1], 2) == 1 {
		slope, threshold = 10, threshold+5
	}
	attack, release, charge := pace(8), pace(60), pace(250)
	gain := signal.Gain(knobs[4])
	o.low[0].Tune(1000)
	o.low[1].Tune(1000)
	for i := range gains {
		a, _ := o.low[0].Process(left[i])
		b, _ := o.low[1].Process(right[i])
		e := o.emphasis.next(knobs[2] / 100)
		heard := decibels(louder(left[i]+e*(2*left[i]-3*a), right[i]+e*(2*right[i]-3*b))) - 0.5*(o.fast+o.slow)
		lit := max(o.slope.next(slope)*(heard-o.threshold.next(threshold)), 0)
		o.lit = max(lit, o.lit+release*(lit-o.lit))
		o.fast += attack * (o.lit - o.fast)
		if o.lit > o.slow {
			o.slow += charge * (o.lit - o.slow)
		} else {
			o.slow += (o.lit - o.slow) / (Rate * (0.5 + 0.1*o.slow))
		}
		gains[i] = fromDecibels(-0.5*(o.fast+o.slow)) * o.gain.next(gain)
		o.drives[i], o.blends[i] = o.drive.next(knobs[3]/100), o.blend.next(knobs[5]/100)
	}
}

func (o *opticalCompressor) voice(side int, samples, gains, _ []float32) {
	tube := &o.tube[side]
	tube.top.Tune(1800)
	// blended at twice the rate, where the dry sound is as late as the wet
	tube.over.Up(o.doubled[:], samples)
	for i := range samples {
		w, wet := o.drives[i], o.blends[i]
		drive := 0.1 + 1.5*(w+w*w)
		in, out := gains[i]*drive, 1/drive
		pair := o.doubled[2*i : 2*i+2]
		for j, dry := range pair {
			pair[j] = blend(dry, glow(dry*in)*out, wet)
		}
	}
	tube.over.Down(samples, o.doubled[:])
	for i, y := range samples {
		low, high := tube.top.Process(tube.offset.Process(y))
		samples[i] = low + (1-0.6*o.drives[i]*o.drives[i]*o.blends[i])*high
	}
}

// glow bends the top of a wave sooner than its bottom, with a slope of 1 at 0.
func glow(sample float32) float32 {
	const bias, rest = 0.5, 0.46211716 // tanh of the bias
	return (signal.Tanh(sample+bias) - rest) / (1 - rest*rest)
}
