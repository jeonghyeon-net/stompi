package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	db := func(name, title string, least, most, normal float32) Param {
		return Param{Name: name, Title: title, Unit: "dB", Min: least, Max: most, Default: normal}
	}
	register(&Kind{Name: "tilt", Title: "Tilt Equalizer", Group: "equalizer",
		About: "One knob from dark to bright",
		New:   func() Block { return &tilt{} },
		Params: []Param{
			db("tilt", "Tilt", -10, 10, 7),
			{Name: "pivot", Title: "Pivot", Unit: "Hz", Min: 150, Max: 4000, Default: 700, Log: true},
			db("low", "Low shelf", -12, 12, 5),
			db("high", "High shelf", -9, 9, 0),
			db("air", "Air", 0, 12, 6),
			{Name: "level", Title: "Level", Unit: "dB", Min: -18, Max: 3, Default: -4},
		}})
}

// tilt leans the whole sound towards its lows or its highs about a pivot,
// which stays as loud as it was, and has a shelf at either end and a wide one
// above for air.
type tilt struct {
	lean           tilter
	low, high, air section
	level          ease
}

func (t *tilt) Process(x, p []float32, _ *Context) {
	const flat = 0.7071
	t.lean.aim(p[0], p[1])
	t.low.aim(signal.LowShelf, 130, flat, p[2])
	t.high.aim(signal.HighShelf, 2500, flat, p[3])
	t.air.aim(signal.HighShelf, 7000, 0.5, p[4])
	level := signal.Gain(p[5])
	for i := range x {
		x[i] = t.lean.process(x[i]) * t.level.next(level)
	}
	filtered(x, &t.low, &t.high, &t.air)
}

// tilter is a filter of first order that turns the lows down by as many dB
// as the highs up. Its pole moves with the gain, so that the pivot stays.
type tilter struct {
	split   signal.OnePole
	db      ease
	hz      glide
	to      float32
	was     float32
	up      float32
	started bool
}

func (t *tilter) aim(db, hz float32) {
	t.to = db
	t.hz.aim(hz)
}

func (t *tilter) process(x float32) float32 {
	db, moved := t.db.next(t.to), t.hz.next()
	if moved || !t.started || db-t.was > 1e-3 || t.was-db > 1e-3 {
		t.was, t.started = db, true
		t.up = fromDecibels(db)
		t.split.Tune(t.hz.hz() * t.up)
	}
	low, high := t.split.Process(x)
	return low/t.up + high*t.up
}
