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
// ratio rises gently with the level. As a limiter it hears what comes in and
// clamps down at once to nearly one level, and every pick presses it further for
// a quarter of a second, however hard it is, so that the sound pumps back up.
// With emphasis it presses the highs first. A tube stage with more second
// harmonic than third follows, and a transformer that swells the lows and
// softens the highs, the more the deeper the reduction.
type opticalCompressor struct {
	low                           [2]signal.OnePole
	lit                           float32 // what the lamp asks for, in dB
	fast, slow, cut               float32 // the two parts of the cut and what they make, in dB
	threshold, slope, cell, press ease
	emphasis, drive, gain, blend  ease
	dull, swell                   ease
	drives, blends, dulls, swells [MaxFrames]float32
	doubled                       [2 * MaxFrames]float32
	player                        player
	pump                          pump
	tube                          [2]struct {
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
	cell, dull, swell := 1.06-0.8*reduction, 0.5+0.5*reduction, 0.15+1.5*reduction
	back, press := float32(1), float32(0)
	// what it takes away is made up for
	gain := reduction*(48*reduction-9.5) - 13.2
	if choice(knobs[1], 2) == 1 {
		slope, threshold, attack, release = 0.88, -12-44*reduction, pace(2), pace(100)
		cell, dull, swell = 0, 0.2, 0.6
		back, press = 0, 30*reduction*reduction
		gain = reduction*(12.7+reduction*(37.8-17*reduction)) - 13.6
	}
	gain = signal.Gain(knobs[4] + gain)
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
		cut := o.cut
		if press := o.press.next(press); press > 0.01 {
			_, pressed := o.pump.next(left[i], right[i], 1, charge)
			cut += press * pressed * (0.6 + 0.4*o.pump.slow) // less in a fast line
		}
		turned, w := fromDecibels(-cut), o.drive.next(knobs[3]/100)
		gains[i] = turned * o.gain.next(gain)
		o.drives[i], o.blends[i] = w, o.blend.next(knobs[5]/100)*o.player.next(left[i], right[i])
		o.swells[i] = o.swell.next(swell) * w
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
		w, wet, dull, swell := o.drives[i], o.blends[i], o.dulls[i], o.swells[i]
		drive := 0.1 + 4*w*w
		in, out := gains[i]*drive, 1/drive
		pair := o.doubled[2*i : 2*i+2]
		for j, dry := range pair {
			warm := glow(dry*in) * out
			bottom, _ := tube.bottom.Process(warm)
			_, top := tube.top.Process(warm)
			pair[j] = blend(dry, roof(warm+swell*bottom-dull*top), wet)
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
