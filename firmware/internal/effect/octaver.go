package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	level := func(name, title string, normal float32) Param {
		return Param{Name: name, Title: title, Unit: "dB", Min: silent, Max: 12, Default: normal}
	}
	register(&Kind{Name: "octaver", Title: "Octaver", Group: "pitch",
		About: "One and two octaves down, for single notes",
		New:   newOctaver, Params: []Param{
			level("dry", "Dry", -3),
			level("down", "One down", 3),
			level("down2", "Two down", silent),
			level("up", "One up", silent),
			{Name: "tone", Title: "Tone", Unit: "Hz", Min: 100, Max: 6000, Default: 900, Log: true},
		}})
}

// octaver plays an octave or two below a single note, as an analog octaver
// does, with no delay: a flip-flop changes state at every period of the note,
// and the note with its sign flipped by it has twice the period. A second
// flip-flop on that gives two octaves down; the note rectified gives one up.
// The idea of the trigger and the divider is in the DAGA 2014 paper
// https://pub.dega-akustik.de/DAGA_2014/data/articles/000089.pdf. A slower
// pitch detector only tunes the filter that the trigger listens to, so that
// harmonics do not trigger it too.
type octaver struct {
	rumble, hiss   signal.OnePole
	tracker        tracker
	rectified      signal.OnePole
	one, two       divider
	in             signal.Envelope
	gate           float32
	open           bool
	fold           signal.Rectifier
	up             signal.OnePole
	tone           [2]signal.StateVariable
	toneHz, hz     float32 // log2, smoothed
	dry, down      signal.Smooth
	down2, upLevel signal.Smooth
}

func newOctaver() Block {
	o := &octaver{toneHz: octaves(900), hz: octaves(220)}
	o.rumble.Tune(25)
	o.hiss.Tune(2000)
	o.up.Tune(30)
	o.rectified.Tune(20)
	o.in.Times(0.002, 0.05)
	o.tracker = newTracker()
	o.one.init()
	o.two.init()
	o.dry.Value = 1
	return o
}

// silent is the least level, which turns a voice off.
const silent = -24

func loudness(db float32) float32 {
	if db <= silent {
		return 0
	}
	return signal.Gain(db)
}

func (o *octaver) Process(x, p []float32, _ *Context) {
	o.toneHz += settle(0.0016, len(x)) * (octaves(p[4]) - o.toneHz)
	o.tone[0].Tune(hertz(o.toneHz), 0.541)
	o.tone[1].Tune(hertz(o.toneHz), 1.307)
	o.hz += settle(0.011, len(x)) * (octaves(o.tracker.hz) - o.hz)
	hz := hertz(o.hz)
	o.one.tune(hz)
	o.two.tune(hz / 2)
	dry, down, down2, up := loudness(p[0]), loudness(p[1]), loudness(p[2]), loudness(p[3])
	for i, in := range x {
		_, v := o.rumble.Process(in)
		v, _ = o.hiss.Process(v)
		o.tracker.next(v)
		level := o.in.Next(v)
		// sputters on a fading note are worse than silence
		if level > 0.0032 { // -50 dB
			o.open = true
		} else if level < 0.002 {
			o.open = false
		}
		target := float32(0)
		if o.open {
			target = 1
		}
		o.gate += 0.004 * (target - o.gate)

		// half a wave has the fundamental of the note even when the note
		// itself has little of it, as low strings often do
		_, half := o.rectified.Process(max(v, 0))
		one := o.one.next(half, v, level)
		two := o.two.next(one, 0.4*one, level)
		_, octave := o.up.Process(2 * o.fold.Process(v))
		sub, _, _ := o.tone[0].Process(o.down.Next(down)*one + 1.5*o.down2.Next(down2)*two)
		sub, _, _ = o.tone[1].Process(sub)
		x[i] = o.dry.Next(dry)*in + o.gate*(sub+o.upLevel.Next(up)*octave)
	}
}

// divider halves the frequency of a note.
type divider struct {
	filter     [2]signal.StateVariable // keep the fundamental, by which it tracks
	level      signal.Envelope
	high       bool // past the upper threshold since the last lower one
	sign, flip float32
	since      int // frames since the last period began
	shortest   int // frames that a period may not be shorter than
}

func (d *divider) init() {
	d.sign, d.flip = 1, 1
	d.level.Times(0.001, 0.01)
}

// tune sets the tracking filter a little below the note, where it passes the
// fundamental and takes the harmonics away, which would cross zero too.
func (d *divider) tune(hz float32) {
	d.filter[0].Tune(0.8*hz, 0.541)
	d.filter[1].Tune(0.8*hz, 1.307)
	d.shortest = int(0.6 * Rate / hz)
}

// next returns the note an octave down, at the level of the input: as much of
// the full sound as it is given, with the fundamental that it tracks by.
func (d *divider) next(x, full, level float32) float32 {
	track, _, _ := d.filter[0].Process(x)
	track, _, _ = d.filter[1].Process(track)
	h := 0.03 * d.level.Next(track)
	d.since++
	switch {
	case track < -h:
		d.high = false
	case track > h && !d.high:
		d.high = true
		if d.since > d.shortest {
			d.since, d.sign = 0, -d.sign
		}
	}
	// turn over in half a millisecond, near the zero crossing
	d.flip = min(max(d.flip+d.sign*(2.0/24), -1), 1)
	return d.flip * (0.5*track*d.scale(level) + 0.8*full)
}

// scale brings the tracking signal, which the filter makes quieter, to the
// level of the input.
func (d *divider) scale(level float32) float32 { return min(level/max(d.level.Level, 1e-6), 30) }
