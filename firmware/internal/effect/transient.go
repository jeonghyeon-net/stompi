package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "transient", Title: "Transient Shaper", Group: "dynamics",
		About: "More pick or less, longer notes or shorter",
		New:   func() Block { return linked(&transient{}) },
		Parameters: []Parameter{
			{Name: "attack", Title: "Attack", Unit: "%", Min: -100, Max: 100, Default: 50},
			{Name: "length", Title: "Attack length", Unit: "ms", Min: 5, Max: 200, Default: 40, Log: true},
			{Name: "sustain", Title: "Sustain", Unit: "%", Min: -100, Max: 100, Default: 30},
			{Name: "level", Title: "Level", Unit: "dB", Min: -24, Max: 6, Default: -4.5},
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

func (t *transient) gains(gains, left, right, knobs []float32) {
	if !t.ready {
		t.late, t.long, t.ready = -120, -120, true
	}
	release, late, long, smooth := pace(30), pace(knobs[1]), pace(4000), pace(1)
	level := signal.Gain(knobs[3])
	mostPick, mostRing := leeway(knobs[0]), leeway(knobs[2])
	for i := range gains {
		now := ride(&t.peak, louder(left[i], right[i]), release)
		t.late = min(now, max(t.late, -80)+late*(now-t.late))
		t.long = max(now, t.long+long*(now-t.long))
		pick := min(now-t.late, mostPick)
		ring := min(1.5*(t.long-now), mostRing)
		decibels := knobs[0]/100*pick + knobs[2]/100*ring
		if decibels > 0 {
			decibels = min(decibels, 15) * awake(now)
		}
		t.gain += smooth * (decibels - t.gain)
		gains[i] = fromDecibels(t.gain) * t.level.next(level)
	}
}

// leeway is by how many dB a knob turned all the way changes a sound: up by less
// than down, which leaves room for the peaks.
func leeway(percent float32) float32 {
	if percent > 0 {
		return 15
	}
	return 24
}
