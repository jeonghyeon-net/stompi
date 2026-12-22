package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "level", Title: "Level", Group: "utility",
		About: "Sets the level, or flips the phase",
		New:   func() Block { return &level{} },
		Params: []Param{
			{Name: "level", Title: "Level", Unit: "dB", Min: -60, Max: 12, Default: 0},
			switchKnob("phase", "Phase", 0, "normal", "inverted"),
		}})
}

// level makes the sound louder or quieter, and turns it upside down.
type level struct{ gain signal.Smooth }

func (l *level) Process(x, p []float32, _ *Context) {
	g := signal.Gain(p[0])
	if p[0] <= -60 {
		g = 0
	}
	if choice(p[1], 2) == 1 {
		g = -g
	}
	for i := range x {
		x[i] *= l.gain.Next(g)
	}
}
