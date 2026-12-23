package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "transient", Title: "Transient Shaper", Group: "dynamics",
		About: "More pick or less, longer notes or shorter",
		New:   func() Block { return linked(&transient{}) },
		Parameters: []Parameter{
			{Name: "attack", Title: "Attack", Unit: "%", Min: -100, Max: 100, Default: 100},
			{Name: "length", Title: "Attack length", Unit: "ms", Min: 5, Max: 200, Default: 25, Log: true},
			{Name: "sustain", Title: "Sustain", Unit: "%", Min: -100, Max: 100, Default: -75},
			{Name: "level", Title: "Level", Unit: "dB", Min: -24, Max: 12, Default: 2},
		}})
}

// transient makes the pick and the ring of a note louder or quieter, however
// loud the note is and whatever came before: the pick is where the level runs ahead of
// one that rises slowly, or a string is struck over others, and the ring where it falls
// behind its own pick.
type transient struct {
	strikes    strikes
	peak       float32
	struck     float32 // 1 at a pick
	fresh, new float32 // 1 at a pick, and for how long the level settles and the note is young
	before     float32 // the level a moment ago, in dB
	late, long float32 // levels in dB
	ring, gain float32 // in dB
	ready      bool
	level      ease
}

func (t *transient) gains(gains, left, right, knobs []float32) {
	if !t.ready {
		t.late, t.long, t.ready = -120, -120, true
	}
	release, late, long, even, smooth := pace(60), pace(knobs[1]), pace(4000), pace(25), pace(2)
	level, settle, short, young := signal.Gain(knobs[3]), pace(80), pace(10), pace(250)
	moment := pace(60)
	top := 4 - knobs[3] // the roof takes the rest
	mostPick, mostRing := leeway(knobs[0]), leeway(knobs[2])
	for i := range gains {
		now := ride(&t.peak, louder(left[i], right[i]), release)
		t.late = min(now, max(t.late, -80)+late*(now-t.late))
		t.struck -= late * t.struck
		t.fresh -= settle * t.fresh
		t.new -= young * t.new
		if t.strikes.next(left[i], right[i], 8) {
			t.struck, t.fresh, t.new, t.ring = 1, 1, 1, 0
		}
		// a softer note after a damped chord
		if t.before += moment * (now - t.before); t.before > now+5 {
			t.fresh, t.new = 1, 1
		}
		t.long = max(now, t.long+(long+short*t.fresh)*(now-t.long))
		pick := min(max(1.5*(now-t.late), 12*t.struck), mostPick)
		t.ring += even * (min(1.5*(t.long-now)+13*(1-t.new), mostRing) - t.ring)
		decibels := knobs[0]/100*pick + knobs[2]/100*t.ring
		if decibels > 0 {
			decibels = min(decibels, 20) * awake(now)
		}
		t.gain += smooth * (decibels - t.gain)
		t.gain = min(t.gain, max(top-now, 0))
		gains[i] = fromDecibels(t.gain) * t.level.next(level)
	}
}

func (t *transient) voice(_ int, samples, gains, _ []float32) {
	for i := range samples {
		samples[i] = roof(samples[i] * gains[i])
	}
}

// leeway is by how many dB a knob turned all the way changes a sound: up by less
// than down, which leaves room for the peaks.
func leeway(percent float32) float32 {
	if percent > 0 {
		return 20
	}
	return 24
}
