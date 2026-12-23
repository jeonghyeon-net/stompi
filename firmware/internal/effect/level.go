package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "level", Title: "Level", Group: "utility",
		About: "Sets the level, or flips the phase",
		New:   func() Block { return &level{} },
		Parameters: []Parameter{
			{Name: "level", Title: "Level", Unit: "dB", Min: -60, Max: 12, Default: 0, OffLeast: true},
			switchKnob("phase", "Phase", 0, "normal", "inverted"),
		}})
}

// level makes the sound louder or quieter, and turns it upside down.
type level struct{ gain signal.Smooth }

func (l *level) Process(samples, knobs []float32, _ *Context) {
	gain := signal.Gain(knobs[0])
	if knobs[0] <= -60 {
		gain = 0
	}
	if choice(knobs[1], 2) == 1 {
		gain = -gain
	}
	for i := range samples {
		samples[i] *= l.gain.Next(gain)
	}
}
