package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/dsp"

func init() {
	level := func(name, title string, on bool) Param {
		p := Param{Name: name, Title: title, Unit: "dB", Min: -60, Max: 6, Default: -60}
		if on {
			p.Default = 0
		}
		return p
	}
	register(&Kind{Name: "octaver", Title: "Octaver", Group: "pitch", New: newOctaver, Params: []Param{
		level("dry", "Dry", true),
		level("down", "One down", true),
		level("down2", "Two down", false),
		level("up", "One up", false),
		{Name: "tone", Title: "Tone", Unit: "Hz", Min: 200, Max: 4000, Default: 800, Log: true},
	}})
}

// octaver plays an octave or two below a single note, as an analog octaver
// does, with no delay: a flip-flop changes state at every period of the
// note, and its sign flipped on the note, filtered down to its fundamental,
// gives a wave of twice the period. A second flip-flop on that gives two
// octaves down; the note rectified gives one up. The idea of the trigger and
// the divider is in the DAGA 2014 paper
// https://pub.dega-akustik.de/DAGA_2014/data/articles/000089.pdf. A slower
// pitch detector only tunes the filter that the trigger listens to, so that
// harmonics do not trigger it too.
type octaver struct {
	rumble, hiss   dsp.OnePole
	pitch          pitch
	rectified      dsp.OnePole
	one, two       divider
	in             dsp.Envelope
	gate           float32
	open           bool
	up             dsp.OnePole
	tone           dsp.SVF
	toneHz, hz     float32 // log2, smoothed
	dry, down      dsp.Smooth
	down2, upLevel dsp.Smooth
}

func newOctaver() Block {
	o := &octaver{toneHz: octaves(800), hz: octaves(110)}
	o.rumble.Tune(25)
	o.hiss.Tune(1500)
	o.up.Tune(30)
	o.rectified.Tune(20)
	o.in.Times(0.002, 0.05)
	o.pitch.init()
	o.one.init()
	o.two.init()
	o.dry.Value = 1
	return o
}

// loudness returns the gain of a level, silent at its least.
func loudness(db float32) float32 {
	if db <= -60 {
		return 0
	}
	return dsp.DB(db)
}

func (o *octaver) Process(x, p []float32, _ *Context) {
	o.toneHz += 0.1 * (octaves(p[4]) - o.toneHz)
	o.tone.Tune(hertz(o.toneHz), 0.707)
	o.hz += 0.5 * (octaves(o.pitch.hz) - o.hz)
	hz := hertz(o.hz)
	o.one.tune(hz)
	o.two.tune(hz / 2)
	dry, down, down2, up := loudness(p[0]), loudness(p[1]), loudness(p[2]), loudness(p[3])
	for i, in := range x {
		_, v := o.rumble.Process(in)
		v, _ = o.hiss.Process(v)
		o.pitch.next(v)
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
		one, track := o.one.next(half, level)
		two, _ := o.two.next(one, level)
		_, octave := o.up.Process(2 * magnitude(track) * o.one.scale(level))
		sub, _, _ := o.tone.Process(o.down.Next(down)*one + o.down2.Next(down2)*two)
		x[i] = o.dry.Next(dry)*in + o.gate*(sub+o.upLevel.Next(up)*octave)
	}
}

func magnitude(x float32) float32 { return max(x, -x) }

// divider halves the frequency of a note.
type divider struct {
	filter     [2]dsp.SVF // keep the fundamental, by which it tracks
	level      dsp.Envelope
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

// next returns the note an octave down, at the level of the input, and the
// note filtered, by which it tracks.
func (d *divider) next(x, level float32) (down, track float32) {
	track, _, _ = d.filter[0].Process(x)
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
	return d.flip * track * d.scale(level), track
}

// scale brings the tracking signal, which the filter makes quieter, to the
// level of the input.
func (d *divider) scale(level float32) float32 { return min(level/max(d.level.Level, 1e-6), 30) }

// pitch finds the frequency of a note, from 25 to 1000 Hz, in a copy of it
// at a sixteenth of the rate, by the cumulative mean normalized difference of
// YIN: de Cheveigné and Kawahara, "YIN, a fundamental frequency estimator for
// speech and music", JASA 111(4), 2002.
type pitch struct {
	filter [2]dsp.SVF // against aliases
	past   [2 * pitchSize]float32
	at     int
	frames int
	hz     float32
}

const (
	pitchEvery  = 16  // frames of the rate to one of the copy
	pitchSize   = 256 // frames of the copy that it keeps
	pitchWindow = 128 // frames that it compares
	pitchLow    = Rate / pitchEvery / 25
	pitchHigh   = Rate / pitchEvery / 1000
)

func (p *pitch) init() {
	p.filter[0].Tune(900, 0.541)
	p.filter[1].Tune(900, 1.307)
	p.hz = 110
}

func (p *pitch) next(x float32) {
	x, _, _ = p.filter[0].Process(x)
	x, _, _ = p.filter[1].Process(x)
	if p.frames++; p.frames%pitchEvery != 0 {
		return
	}
	p.at = (p.at + 1) % pitchSize
	p.past[p.at], p.past[p.at+pitchSize] = x, x
	if p.frames == 8*pitchEvery {
		p.frames = 0
		p.estimate()
	}
}

func (p *pitch) estimate() {
	s := p.past[p.at+1 : p.at+1+pitchSize] // oldest first
	var d [pitchLow + 2]float32
	var sum, energy float32
	for _, v := range s[pitchSize-pitchWindow:] {
		energy += v * v
	}
	if energy < 1e-9 {
		return
	}
	for lag := 1; lag < len(d); lag++ {
		var e float32
		for j := pitchSize - pitchWindow; j < pitchSize; j++ {
			v := s[j] - s[j-lag]
			e += v * v
		}
		sum += e
		d[lag] = e * float32(lag) / max(sum, 1e-20)
	}
	// the first dip about as deep as the deepest, which may be a multiple of
	// the period that the copy happens to match better between its frames
	deepest := pitchHigh
	for lag := pitchHigh; lag <= pitchLow; lag++ {
		if d[lag] < d[deepest] {
			deepest = lag
		}
	}
	if d[deepest] > 0.4 {
		return // no note, or more than one
	}
	enough := max(0.15, 2*d[deepest])
	for lag := pitchHigh; lag <= deepest; lag++ {
		if d[lag] > d[lag-1] || d[lag] > d[lag+1] {
			continue
		}
		// a parabola through the dip finds it between frames
		a, b, c := d[lag-1], d[lag], d[lag+1]
		at, bottom := float32(lag), b
		if den := a - 2*b + c; den > 0 {
			at += 0.5 * (a - c) / den
			bottom -= (a - c) * (a - c) / (8 * den)
		}
		if bottom < enough {
			p.hz = Rate / pitchEvery / at
			return
		}
	}
}
