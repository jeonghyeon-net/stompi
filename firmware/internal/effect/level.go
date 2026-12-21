package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/dsp"

func init() {
	register(&Kind{Name: "level", Title: "Level", Group: "utility", New: func() Block { return &level{} },
		Params: []Param{{Name: "level", Title: "Level", Unit: "dB", Min: -60, Max: 12, Default: 0}}})
}

// level makes the sound louder or quieter.
type level struct{ gain dsp.Smooth }

func (l *level) Process(x, p []float32, _ *Context) {
	g := dsp.DB(p[0])
	if p[0] <= -60 {
		g = 0
	}
	for i := range x {
		x[i] *= l.gain.Next(g)
	}
}
