package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "vibe", Title: "Photo Vibe", Group: "modulation",
		About: "A lamp and four photocells: throbbing and deep",
		New:   func() Block { return wide(&vibe{oscillator: newOscillator(1.4)}) },
		Parameters: []Parameter{
			sweepRate(0.1, 12, 1.4),
			sweepSync,
			percentKnob("depth", "Depth", 0, 60),
			switchKnob("mode", "Mode", 0, "chorus", "vibrato"),
			{Name: "center", Title: "Lamp", Unit: "Hz", Min: 250, Max: 2500, Default: 450, Log: true},
			percentKnob("throb", "Throb", 0, 35),
			spreadKnob(20),
		}})
}

// photocells are the frequencies of the four allpass stages against the swept
// one, as far apart as the capacitors of the old photocell phasers were, so
// that the sweep throbs rather than whooshes.
var photocells = [...]float32{1, 3.3, 0.24, 9}

// vibe is one lamp in the middle of four photo resistors: it flares up quickly
// and dims slowly, and with it go the phase and the level.
type vibe struct {
	oscillator oscillator
	knobs      eased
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
		depth, throb, dry := smoothed[2]/100, smoothed[5]/100, 1-smoothed[3]
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &v.sides[s]
			light := side.lamp.next(0.5+0.5*signal.Sine(phase+float32(s)*smoothed[6]/200), v.oscillator.frequency.Value*float32(count))
			at := smoothed[4] * signal.Exp2(2.6*depth*(2*light-1))
			for i := range side.gains {
				side.gains[i].to(signal.AllpassGain(at*photocells[i]), count)
			}
			level := 0.8 + 1.1*throb*(light-0.6)
			side.mix.to(level*dry, level*(1.2-0.35*dry), count)
			for i, dry := range samples {
				y := dry
				for j := range side.stages {
					y = side.stages[j].Process(y, side.gains[j].next())
				}
				samples[i] = side.mix.next(dry, y)
			}
		}
		left, right = left[count:], right[count:]
	}
}
