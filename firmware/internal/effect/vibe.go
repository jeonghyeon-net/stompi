package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "vibe", Title: "Photo Vibe", Group: "modulation",
		About: "A lamp and four photocells: throbbing and deep",
		New:   func() Block { return wide(&vibe{oscillator: newOscillator(1.8)}) },
		Parameters: []Parameter{
			sweepRate(0.1, 12, 1.8),
			sweepSync,
			percentKnob("depth", "Depth", 0, 80),
			switchKnob("mode", "Mode", 0, "chorus", "vibrato"),
			{Name: "center", Title: "Lamp", Unit: "Hz", Min: 250, Max: 2500, Default: 850, Log: true},
			percentKnob("throb", "Throb", 0, 60),
			spreadKnob(20),
		}})
}

// photocells are the frequencies of the four allpass stages against the notch
// that sweeps the middle, as far apart as the capacitors measured in "Digital
// Grey Box Model of the Uni-Vibe Effects Pedal", DAFx-19: 15, 220, 0.47 and
// 4.7 nF. The other notch passes below the guitar, whose lows throb but do not
// vanish.
var photocells = [...]float32{0.1, 0.0068, 3.2, 0.32}

// vibe is one lamp in the middle of four photo resistors: it flares up quickly
// and dims slowly, and with it go the phase and the level.
type vibe struct {
	oscillator oscillator
	knobs      eased
	distance   distance
	sides      [2]struct {
		lamp   lamp
		gains  [len(photocells)]slide
		stages [len(photocells)]signal.Allpass
		mix    mixer
	}
}

func (v *vibe) ProcessStereo(left, right, knobs []float32, context *Context) {
	frequency := sweepTarget(knobs[0], knobs[1], context)
	for len(left) > 0 {
		count := min(len(left), span)
		phase, smoothed := v.oscillator.span(frequency, count), v.knobs.span(knobs)
		depth, throb, spread, dry := smoothed[2]/100, smoothed[5]/100, smoothed[6]/100, 1-smoothed[3]
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &v.sides[s]
			light := side.lamp.next(0.5+0.5*signal.Sine(phase+0.5*float32(s)*spread), v.oscillator.frequency.Value*float32(count))
			at := smoothed[4] * signal.Exp2(2.6*depth*(2*light-1)+(2*float32(s)-1)*spread)
			for i := range side.gains {
				side.gains[i].to(signal.AllpassGain(at*photocells[i]), count)
			}
			level := 0.69 + (0.95*throb+0.13*beyond(throb, 0.35))*(light-0.6)
			side.mix.to(level*dry, level*(1.35-0.5*dry), count)
			for i, dry := range samples {
				y := dry
				for j := range side.stages {
					y = side.stages[j].Process(y, side.gains[j].next())
				}
				samples[i] = side.mix.next(dry, y)
			}
		}
		v.distance.process(left[:count], right[:count], beyond(spread, 0.2))
		left, right = left[count:], right[count:]
	}
}
