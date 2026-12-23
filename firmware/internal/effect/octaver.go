package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	level := func(name, title string, normal float32) Parameter {
		return Parameter{Name: name, Title: title, Unit: "dB", Min: silent, Max: 12, Default: normal, OffLeast: true}
	}
	register(&Kind{Name: "octaver", Title: "Octaver", Group: "pitch",
		About: "A growling bass one and two octaves under single notes",
		New:   newOctaver, Parameters: []Parameter{
			level("dry", "Dry", -12),
			level("down", "One down", 0),
			level("down2", "Two down", -6),
			level("up", "One up", silent),
			{Name: "tone", Title: "Tone", Unit: "Hz", Min: 100, Max: 6000, Default: 1200, Log: true},
		}})
}

// octaver plays an octave or two below a single note, as an analog octaver
// does, with no delay: a flip-flop changes state at every period of the note,
// and the note with its sign flipped by it has twice the period. A second
// flip-flop on that gives two octaves down; the note rectified gives one up.
// The idea of the trigger and the divider is in the DAGA 2014 paper
// https://pub.dega-akustik.de/DAGA_2014/data/articles/000089.pdf. A slower
// pitch detector only tunes the filter that the trigger listens to, so that
// harmonics do not trigger it too. Under a chord, which would only sputter, it
// hums an octave below one note.
type octaver struct {
	rumble, hiss             signal.OnePole
	melody                   melody
	picks                    picks
	single                   float32 // 1 for a note, 0 for a chord
	hum                      signal.Oscillator
	rectified                signal.OnePole
	one, two                 divider
	in                       signal.Envelope
	even                     signal.OnePole // its level without the beats of a chord
	gate                     float32
	open                     bool
	fold                     signal.Rectifier
	up                       signal.OnePole
	tone                     [2]signal.StateVariable
	toneFrequency, frequency float32 // log2, smoothed
	dry, down                signal.Smooth
	down2, upLevel           signal.Smooth
}

func newOctaver() Block {
	octaver := &octaver{toneFrequency: octaves(1200), frequency: octaves(220)}
	octaver.rumble.Tune(25)
	octaver.hiss.Tune(2000)
	octaver.up.Tune(30)
	octaver.rectified.Tune(20)
	octaver.in.Times(0.002, 0.05)
	octaver.even.Tune(12)
	octaver.melody = newMelody()
	octaver.one.init()
	octaver.two.init()
	octaver.dry.Value = 1
	return octaver
}

const octaverStep = 16 // frames for which the filters stay as they are

// silent is the least level, which turns a voice off.
const silent = -24

func loudness(decibels float32) float32 {
	if decibels <= silent {
		return 0
	}
	return signal.Gain(decibels)
}

func (o *octaver) Process(samples, knobs []float32, _ *Context) {
	o.toneFrequency += settle(0.0016, len(samples)) * (octaves(knobs[4]) - o.toneFrequency)
	o.tone[0].Tune(hertz(o.toneFrequency), 0.541)
	o.tone[1].Tune(hertz(o.toneFrequency), 1.307)
	dry, down, down2, up := loudness(knobs[0]), loudness(knobs[1]), loudness(knobs[2]), loudness(knobs[3])
	var frequency float32
	for i, in := range samples {
		if i%octaverStep == 0 {
			o.frequency += settle(0.011, octaverStep) * (octaves(o.melody.note) - o.frequency)
			frequency = hertz(o.frequency)
			o.one.tune(frequency)
			o.two.tune(frequency / 2)
		}
		_, value := o.rumble.Process(in)
		value, _ = o.hiss.Process(value)
		o.picks.next(in)
		o.melody.next(value, o.picks.onsets)
		if o.melody.chord {
			o.single -= 0.002 * o.single
		} else {
			o.single += 0.002 * (1 - o.single)
		}
		level := o.in.Next(value)
		even, _ := o.even.Process(level)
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
		_, half := o.rectified.Process(max(value, 0))
		one := o.single*o.one.next(half, value, level) + (1-o.single)*0.7*even*square(o.hum.Next(frequency/2), 0.5*frequency/Rate)
		two := o.two.next(one, 0.4*one, level)
		_, octave := o.up.Process(2 * o.fold.Process(value))
		sub, _, _ := o.tone[0].Process(o.down.Next(down)*one + 1.5*o.down2.Next(down2)*two)
		sub, _, _ = o.tone[1].Process(sub)
		samples[i] = o.dry.Next(dry)*in + o.gate*(sub+o.upLevel.Next(up)*octave)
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
	period     float32
	steady     bool    // whether the last period was as long as the note says
	open       float32 // follows steady
}

func (d *divider) init() {
	d.sign, d.flip = 1, 1
	d.level.Times(0.001, 0.01)
}

// tune sets the tracking filter a little below the note, where it passes the
// fundamental and takes the harmonics away, which would cross zero too.
func (d *divider) tune(frequency float32) {
	d.filter[0].Tune(0.8*frequency, 0.541)
	d.filter[1].Tune(0.8*frequency, 1.307)
	d.period = Rate / frequency
	d.shortest = int(0.6 * d.period)
}

// next returns the note an octave down, at the level of the input: as much of
// the full sound as it is given, with the fundamental that it tracks by.
func (d *divider) next(sample, full, level float32) float32 {
	track, _, _ := d.filter[0].Process(sample)
	track, _, _ = d.filter[1].Process(track)
	hysteresis := 0.03 * d.level.Next(track)
	d.since++
	switch {
	case track < -hysteresis:
		d.high = false
	case track > hysteresis && !d.high:
		d.high = true
		if d.since > d.shortest {
			d.steady = near(float32(d.since), d.period, 0.25)
			d.since, d.sign = 0, -d.sign
		}
	}
	// a note that it does not know yet would only sputter
	open := float32(0)
	if d.steady && float32(d.since) < 1.5*d.period {
		open = 1
	}
	d.open += 0.005 * (open - d.open)
	// turn over in half a millisecond, near the zero crossing
	d.flip = min(max(d.flip+d.sign*(2.0/24), -1), 1)
	return d.open * d.flip * (0.5*track*d.scale(level) + 0.8*full)
}

// scale brings the tracking signal, which the filter makes quieter, to the
// level of the input.
func (d *divider) scale(level float32) float32 { return min(level/max(d.level.Level, 1e-6), 30) }
