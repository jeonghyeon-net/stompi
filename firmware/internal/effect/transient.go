package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "transient", Title: "Transient Shaper", Group: "dynamics",
		About: "More pick or less, longer notes or shorter",
		New:   func() Block { return linked(&transient{}) },
		Params: []Param{
			{Name: "attack", Title: "Attack", Unit: "%", Min: -100, Max: 100, Default: 60},
			{Name: "length", Title: "Attack length", Unit: "ms", Min: 5, Max: 200, Default: 40, Log: true},
			{Name: "sustain", Title: "Sustain", Unit: "%", Min: -100, Max: 100, Default: -70},
			{Name: "level", Title: "Level", Unit: "dB", Min: -24, Max: 6, Default: -4},
		}})
}

// transient makes the pick and the ring of a note louder or quieter, however
// loud the note is: the pick is where the level runs ahead of one that rises
// slowly, and the ring where it falls behind one that falls slowly.
type transient struct {
	peak       float32
	late, long float32 // levels in dB
	gain       float32 // in dB
	ready      bool
	level      ease
}

func (t *transient) gains(g, l, r, p []float32) {
	if !t.ready {
		t.late, t.long, t.ready = -120, -120, true
	}
	release, late, long, smooth := pace(30), pace(p[1]), pace(4000), pace(1)
	level := signal.Gain(p[3])
	for i := range g {
		now := ride(&t.peak, louder(l[i], r[i]), release)
		t.late = min(now, max(t.late, -80)+late*(now-t.late))
		t.long = max(now, t.long+long*(now-t.long))
		pick := min(now-t.late, 24)
		ring := min(1.5*(t.long-now), 24)
		db := p[0]/100*pick + p[2]/100*ring
		if db > 0 {
			db = min(db, 18) * awake(now)
		}
		t.gain += smooth * (db - t.gain)
		g[i] = fromDecibels(t.gain) * t.level.next(level)
	}
}
