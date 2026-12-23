package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "optical-compressor", Title: "Optical Compressor", Group: "dynamics",
		About: "Dark, thick and slow, warmed by tubes and lit by a lamp",
		New:   func() Block { return linked(&opticalCompressor{}) },
		Parameters: []Parameter{
			percentKnob("reduction", "Peak reduction", 0, 70),
			switchKnob("mode", "Mode", 0, "compress", "limit"),
			percentKnob("emphasis", "Emphasis", 0, 0),
			percentKnob("warmth", "Warmth", 0, 80),
			{Name: "gain", Title: "Gain", Unit: "dB", Min: 0, Max: 30, Default: 14},
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// opticalCompressor levels the sound as a lamp that shines on a photo resistor
// does. The cell lets go of half its cut in some 60 ms, and of the rest over
// seconds, the slower the longer it was lit. It hears its own output, so its
// ratio rises gently with the level. As a limiter it hears what comes in, clamps
// down at once, the deeper the harder it is hit, and pumps back up, without the slow part. With emphasis it presses the highs first. A tube
// stage with more second harmonic than third follows, and a transformer that swells
// the lows and softens the highs.
type opticalCompressor struct {
	low                          [2]signal.OnePole
	lit                          float32 // what the lamp asks for, in dB
	fast, slow, cut              float32 // the two parts of the cut and what they make, in dB
	threshold, slope, cell, dull ease
	emphasis, drive, gain, blend ease
	drives, blends, dulls        [MaxFrames]float32
	doubled                      [2 * MaxFrames]float32
	player                       player
	tube                         [2]struct {
		over   signal.Twice
		offset signal.OffsetBlocker
		bottom signal.OnePole
		top    signal.OnePole
	}
}

func (o *opticalCompressor) gains(gains, left, right, knobs []float32) {
	reduction := knobs[0] / 100
	slope, threshold := reduction*(0.4+4.5*reduction*reduction), -8-60*reduction
	attack, release, charge := pace(16-15*reduction), pace(60), pace(250)
	limits := choice(knobs[1], 2) == 1
	if limits {
		slope, threshold, attack, release = 1.7, -12-44*reduction, pace(2), pace(250)
	}
	// what it takes away is made up for
	gain := signal.Gain(knobs[4] - 15.8 + reduction*(48*reduction-6.5))
	cell, dull, back := float32(0.5), float32(0.85), float32(1)
	if limits {
		gain, cell, dull, back = signal.Gain(knobs[4]-14+44*reduction), 0, 0.4, 0
	}
	o.low[0].Tune(1000)
	o.low[1].Tune(1000)
	for i := range gains {
		a, _ := o.low[0].Process(left[i])
		b, _ := o.low[1].Process(right[i])
		e := o.emphasis.next(knobs[2] / 100)
		heard := decibels(louder(left[i]+e*(2*left[i]-3*a), right[i]+e*(2*right[i]-3*b))) - back*o.cut
		lit := max(o.slope.next(slope)*(heard-o.threshold.next(threshold)), 0)
		o.lit = max(lit, o.lit+release*(lit-o.lit))
		o.fast += attack * (o.lit - o.fast)
		if o.lit > o.slow {
			o.slow += charge * (o.lit - o.slow)
		} else {
			o.slow += (o.lit - o.slow) / (Rate * (0.5 + 0.1*o.slow))
		}
		o.cut = o.fast + o.cell.next(cell)*(o.slow-o.fast)
		turned, w := fromDecibels(-o.cut), o.drive.next(knobs[3]/100)
		gains[i] = turned * o.gain.next(gain)
		o.drives[i], o.blends[i] = w, o.blend.next(knobs[5]/100)*o.player.next(left[i], right[i])
		o.dulls[i] = 1 - (1-o.dull.next(dull)*w)*(1-e*(1-turned))
	}
}

func (o *opticalCompressor) voice(side int, samples, gains, _ []float32) {
	tube := &o.tube[side]
	tube.bottom.Tune(220 / 2) // at twice the rate
	tube.top.Tune((1500 - 1150*o.emphasis.Value) / 2)
	// blended at twice the rate, where the dry sound is as late as the wet
	tube.over.Up(o.doubled[:], samples)
	for i := range samples {
		w, wet, dull := o.drives[i], o.blends[i], o.dulls[i]
		drive := 0.1 + 4*w*w
		in, out := gains[i]*drive, 1/drive
		pair := o.doubled[2*i : 2*i+2]
		for j, dry := range pair {
			warm := glow(dry*in) * out
			bottom, _ := tube.bottom.Process(warm)
			_, top := tube.top.Process(warm)
			pair[j] = blend(dry, roof(warm+1.2*w*bottom-dull*top), wet)
		}
	}
	tube.over.Down(samples, o.doubled[:])
	for i, y := range samples {
		samples[i] = tube.offset.Process(y)
	}
}

// glow bends the top of a wave sooner than its bottom, with a slope of 1 at 0.
func glow(sample float32) float32 {
	const bias, rest = 0.5, 0.46211716 // tanh of the bias
	return (signal.Tanh(sample+bias) - rest) / (1 - rest*rest)
}
