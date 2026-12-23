package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	decibels := func(name, title string, least, most, normal float32) Parameter {
		return Parameter{Name: name, Title: title, Unit: "dB", Min: least, Max: most, Default: normal}
	}
	register(&Kind{Name: "tilt", Title: "Tilt Equalizer", Group: "equalizer",
		About: "One knob from dark to bright",
		New:   func() Block { return &tilt{} },
		Parameters: []Parameter{
			decibels("tilt", "Tilt", -11, 11, 8),
			{Name: "pivot", Title: "Pivot", Unit: "Hz", Min: 100, Max: 5000, Default: 650, Log: true},
			decibels("low", "Low shelf", -15, 15, 0),
			decibels("high", "High shelf", -9, 9, -3),
			decibels("air", "Air", 0, 18, 3),
			{Name: "level", Title: "Level", Unit: "dB", Min: -12, Max: 3, Default: 2.5},
		}})
}

// tilt leans the whole sound towards its lows or its highs about a pivot,
// and has a shelf at either end and a wide one above for air. All of it stays about
// as loud, and the hardest picks, which highs would let jump out, bend before full scale.
type tilt struct {
	lean           tilter
	low, high, air section
	level          ease
}

func (t *tilt) Process(samples, knobs []float32, _ *Context) {
	const flat = 0.7071
	t.lean.aim(knobs[0], knobs[1])
	t.low.aim(signal.LowShelf, 130, flat, knobs[2])
	t.high.aim(signal.HighShelf, 2500, flat, knobs[3])
	t.air.aim(signal.HighShelf, 3000, 0.5, knobs[4])
	middle := float32(560) // of what is heard once it leans that way
	if knobs[0] < 0 {
		middle = 250
	}
	level := signal.Gain(knobs[5] + min(-0.75*leaned(knobs[0], knobs[1], middle), 6) - 0.25*max(knobs[2], 0) - 0.55*max(knobs[3], 0) - 0.4*knobs[4])
	for i := range samples {
		samples[i] = t.lean.process(samples[i]) * t.level.next(level)
	}
	filtered(samples, &t.low, &t.high, &t.air)
	for i, v := range samples {
		samples[i] = bounded(v, 0.2, 0.6)
	}
}

// bounded leaves a sample as it is up to a size, and bends what is above it towards the most
// there may be, as a guitar's hardest picks are.
func bounded(sample, from, most float32) float32 {
	if size := max(sample, -sample); size > from {
		return sample / size * (from + (most-from)*signal.Tanh((size-from)/(most-from)))
	}
	return sample
}

// picked bends the hardest picks before full scale.
func picked(samples []float32) {
	for i, v := range samples {
		samples[i] = bounded(v, 0.3, 0.75)
	}
}

// leaned returns the gain of a tilter at a frequency, in dB.
func leaned(decibels, pivot, frequency float32) float32 {
	up := signal.Gain(decibels)
	part := frequency / (pivot * up)
	part, up = part*part, up*up
	return 3.0103 * signal.Log2((1/up+part*up)/(1+part))
}

// tilter is a filter of first order that turns the lows down by as many dB
// as the highs up. Its pole moves with the gain, so that the pivot stays.
type tilter struct {
	split     signal.OnePole
	decibels  ease
	frequency glide
	to        float32
	was       float32
	up        float32
	started   bool
}

func (t *tilter) aim(decibels, frequency float32) {
	t.to = decibels
	t.frequency.aim(frequency)
}

func (t *tilter) process(sample float32) float32 {
	decibels, moved := t.decibels.next(t.to), t.frequency.next()
	if moved || !t.started || decibels-t.was > 1e-3 || t.was-decibels > 1e-3 {
		t.was, t.started = decibels, true
		t.up = fromDecibels(decibels)
		t.split.Tune(t.frequency.frequency() * t.up)
	}
	low, high := t.split.Process(sample)
	return low/t.up + high*t.up
}
