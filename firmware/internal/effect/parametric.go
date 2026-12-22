package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	hz := func(name, title string, low, high, value float32) Param {
		return Param{Name: name, Title: title, Unit: "Hz", Min: low, Max: high, Default: value, Log: true}
	}
	db := func(name, title string) Param { return Param{Name: name, Title: title, Unit: "dB", Min: -15, Max: 15} }
	q := func(name, title string) Param {
		return Param{Name: name, Title: title, Min: 0.3, Max: 8, Default: 1, Log: true}
	}
	register(&Kind{Name: "parametric-equalizer", Title: "Parametric Equalizer", Group: "equalizer",
		About: "Cuts, shelves and two peaks to place anywhere",
		New:   func() Block { return &parametric{level: signal.Smooth{Value: 1}} },
		Params: []Param{
			hz("cut1", "Low cut", 20, 1000, 20),
			hz("frequency1", "Low shelf", 40, 800, 120), db("gain1", "Low shelf gain"),
			hz("frequency2", "Peak 1", 60, 8000, 500), db("gain2", "Peak 1 gain"), q("quality2", "Peak 1 quality"),
			hz("frequency3", "Peak 2", 200, 16000, 2000), db("gain3", "Peak 2 gain"), q("quality3", "Peak 2 quality"),
			hz("frequency4", "High shelf", 1000, 16000, 5000), db("gain4", "High shelf gain"),
			hz("cut2", "High cut", 1000, 20000, 20000),
			{Name: "level", Title: "Level", Unit: "dB", Min: -12, Max: 12},
		}})
}

// parametric is a low cut, a low shelf, two bells, a high shelf and a high
// cut, in that order.
type parametric struct {
	bands [6]section
	level signal.Smooth
}

func (e *parametric) Process(x, p []float32, _ *Context) {
	const flat = 0.7071
	e.bands[0].aim(signal.HighPass, p[0], flat, 0)
	e.bands[1].aim(signal.LowShelf, p[1], flat, p[2])
	e.bands[2].aim(signal.Bell, p[3], p[5], p[4])
	e.bands[3].aim(signal.Bell, p[6], p[8], p[7])
	e.bands[4].aim(signal.HighShelf, p[9], flat, p[10])
	e.bands[5].aim(signal.LowPass, p[11], flat, 0)
	b := &e.bands
	filtered(x, &b[0], &b[1], &b[2], &b[3], &b[4], &b[5])
	e.level.Scale(x, signal.Gain(p[12]))
}
