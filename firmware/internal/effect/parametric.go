package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	frequency := func(name, title string, low, high, value float32) Parameter {
		return Parameter{Name: name, Title: title, Unit: "Hz", Min: low, Max: high, Default: value, Log: true}
	}
	decibels := func(name, title string, value float32) Parameter {
		return Parameter{Name: name, Title: title, Unit: "dB", Min: -15, Max: 15, Default: value}
	}
	quality := func(name, title string, value float32) Parameter {
		return Parameter{Name: name, Title: title, Min: 0.25, Max: 6, Default: value, Log: true}
	}
	register(&Kind{Name: "parametric-equalizer", Title: "Parametric Equalizer", Group: "equalizer",
		About: "Cuts, shelves and two peaks to place anywhere",
		New:   func() Block { return &parametric{level: signal.Smooth{Value: 1}} },
		Parameters: []Parameter{
			lowCutKnob("cut1", 40, 1000, 110),
			frequency("frequency1", "Low shelf", 60, 1000, 200), decibels("gain1", "Low shelf gain", -9),
			frequency("frequency2", "Peak 1", 60, 8000, 850), decibels("gain2", "Peak 1 gain", 13), quality("quality2", "Peak 1 quality", 1.2),
			frequency("frequency3", "Peak 2", 300, 10000, 2200), decibels("gain3", "Peak 2 gain", 10), quality("quality3", "Peak 2 quality", 1.4),
			frequency("frequency4", "High shelf", 800, 12000, 2500), decibels("gain4", "High shelf gain", -10),
			highCutKnob("cut2", 300, 16000, 10000),
			{Name: "level", Title: "Level", Unit: "dB", Min: -12, Max: 12, Default: -4.2},
		}})
}

// parametric is a low cut, a low shelf, two bells, a high shelf and a high
// cut, in that order. At first it pushes the middle, as a solo needs it.
type parametric struct {
	bands [6]section
	level signal.Smooth
}

func (e *parametric) Process(samples, knobs []float32, _ *Context) {
	const flat = 0.7071
	e.bands[0].aim(signal.HighPass, passing(knobs[0], 40), flat, 0)
	e.bands[1].aim(signal.LowShelf, knobs[1], flat, knobs[2])
	e.bands[2].aim(signal.Bell, knobs[3], knobs[5], knobs[4])
	e.bands[3].aim(signal.Bell, knobs[6], knobs[8], knobs[7])
	e.bands[4].aim(signal.HighShelf, knobs[9], flat, knobs[10])
	e.bands[5].aim(signal.LowPass, passing(knobs[11], 16000), flat, 0)
	bands := &e.bands
	filtered(samples, &bands[0], &bands[1], &bands[2], &bands[3], &bands[4], &bands[5])
	e.level.Scale(samples, signal.Gain(knobs[12]))
	picked(samples)
}
