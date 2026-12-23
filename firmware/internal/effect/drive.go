package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// The knobs that the drives share, the last of each: the level, and for a
// bass above all the lows below a frequency, which stay clean, and the blend, from
// the clean sound to only the drive.
var (
	levelParameter = Parameter{Name: "level", Title: "Level", Unit: "dB", Min: -24, Max: 12}
	lowsParameter  = Parameter{Name: "lows", Title: "Clean lows", Unit: "Hz", Min: 30, Max: 3000, Default: 30, Log: true, OffLeast: true}
	blendParameter = Parameter{Name: "blend", Title: "Blend", Unit: "%", Min: 0, Max: 100, Default: 100}
)

func driveParameters(own ...Parameter) []Parameter {
	return append(own, levelParameter, lowsParameter, blendParameter)
}

// lag is how many frames the way to four times the rate and back takes, which
// the clean sound beside it waits.
const lag = 4

// drive is what the drives have about their clipping: the clean sound beside
// it, four times the rate, and the level.
type drive struct {
	split
	clipping
	low, high [lag + MaxFrames]float32
	last      int // frames in the block before
	clean     signal.Smooth
	louder    signal.Smooth // than at a level of 0 dB
}

// part leaves what to drive in the samples, and keeps the rest.
func (d *drive) part(samples, knobs []float32) {
	if d.at.aim(knobs[len(knobs)-2]) {
		d.tune()
	}
	copy(d.low[:lag], d.low[d.last:])
	copy(d.high[:lag], d.high[d.last:])
	d.last = len(samples)
	for i, v := range samples {
		d.low[lag+i], d.high[lag+i] = d.parts(v)
	}
	copy(samples, d.high[lag:])
}

// join puts the clean sound back beside the driven, which trim, in dB, brings
// to the level of a guitar.
func (d *drive) join(samples, knobs []float32, trim float32) {
	d.out(samples, trim)
	for i, v := range samples {
		samples[i] = d.low[i] + v
	}
	d.mix(samples, knobs)
}

// mix blends the driven sound with the clean one, and sets the level of both.
func (d *drive) mix(samples, knobs []float32) {
	knobs = knobs[len(knobs)-3:]
	louder := signal.Gain(knobs[0]) - 1
	for i, v := range samples {
		clean := d.clean.Next(1 - knobs[2]/100)
		samples[i] = blend(v, d.low[i]+d.high[i], clean) * (1 + d.louder.Next(louder))
	}
}

// clipping takes a sound to four times the rate, where it clips, and back.
type clipping struct {
	quad   signal.Quad
	wide   [4 * MaxFrames]float32
	offset signal.OffsetBlocker
	level  signal.Smooth
}

func (s *clipping) up(samples []float32) []float32 {
	values := s.wide[:4*len(samples)]
	s.quad.Up(values, samples)
	return values
}

func (s *clipping) down(samples, values []float32) { s.quad.Down(samples, values) }

// out sets the level, in dB, and takes away what uneven clipping leaves
// standing.
func (s *clipping) out(samples []float32, decibels float32) {
	level := signal.Gain(decibels)
	for i, v := range samples {
		samples[i] = s.offset.Process(v) * s.level.Next(level)
	}
}

// split parts the sound at a frequency into lows, which stay clean, and
// highs, which the drive gets: a Linkwitz-Riley crossover of fourth order,
// two Butterworth filters in a row each way, whose parts add up to the sound
// with only its phase turned. So the clean highs that blend in go through the
// same turn.
type split struct {
	first, lows, highs signal.StateVariable
	at                 glide
}

func (s *split) tune() {
	s.first.Tune(s.at.frequency(), math.Sqrt2/2)
	s.lows.Follow(&s.first)
	s.highs.Follow(&s.first)
}

// parts returns the lows and the highs of a frame.
func (s *split) parts(sample float32) (float32, float32) {
	if s.at.next() {
		s.tune()
	}
	l, _, h := s.first.Process(sample)
	l, _, _ = s.lows.Process(l)
	_, _, h = s.highs.Process(h)
	return l, h
}

// touch follows how loud the playing is without the ripple of its waves,
// which would fold back when it turns a gain.
type touch struct {
	signal.Envelope
	calm signal.OnePole
}

func newTouch(attack, release float32) touch {
	touch := touch{calm: pole(25, 1)}
	touch.Times(attack, release)
	return touch
}

func (f *touch) next(sample float32) float32 {
	y, _ := f.calm.Process(f.Next(sample))
	return y
}

// hush lets the hiss and the hum of a guitar at rest fall, which the gain of a drive lifts
// nearly to the level of the playing. No note that is heard is as quiet.
type hush struct {
	loud  touch
	gains [MaxFrames]float32
}

func newHush() hush { return hush{loud: newTouch(0.002, 0.1)} }

// hear takes the guitar before the drive.
func (h *hush) hear(samples []float32) {
	for i, v := range samples {
		loud := h.loud.next(v) / 0.0011
		loud *= loud * loud
		h.gains[i] = loud / (loud + 1)
	}
}

func (h *hush) fade(samples []float32) {
	for i := range samples {
		samples[i] *= h.gains[i]
	}
}

// pole returns a filter at a frequency, for a sound at times the rate.
func pole(frequency, times float32) (onePole signal.OnePole) {
	onePole.Tune(frequency / times)
	return onePole
}

// uneven bends a sound about a point off the middle, and so one side of it
// before the other, which makes even harmonics.
type uneven struct {
	offset
	bend signal.Bend
}

func (u *uneven) process(values []float32, at float32) {
	u.add(values, at)
	u.bend.Process(values)
	u.take(values, signal.Bent(u.at))
}

// offset moves a sound off the middle of a curve, and afterwards takes away
// where silence comes to rest on it, so that it may move without a thump.
type offset struct {
	at, rest float32
}

func (o *offset) add(values []float32, at float32) {
	now, step := o.at, 0.0005*at
	for i := range values {
		now = 0.9995*now + step
		values[i] += now
	}
	o.at = now
}

func (o *offset) take(values []float32, rest float32) {
	now, step := o.rest, (rest-o.rest)/float32(len(values))
	for i := range values {
		now += step
		values[i] -= now
	}
	o.rest = rest
}

// turned returns what a knob in percent makes of a range, in ratios.
func turned(percent, from, to float32) float32 {
	return from * signal.Exp2(percent/100*signal.Log2(to/from))
}

// glide moves a frequency in octaves, in steps of some frames, in about 20 ms.
type glide struct {
	now, to float32 // log2 Hz
	ready   bool
	frame   int
}

const glideStep = 8 // frames

// aim sets where it glides to, and reports whether it moved there at once.
func (g *glide) aim(frequency float32) bool {
	g.to = signal.Log2(frequency)
	if !g.ready {
		g.now, g.ready = g.to, true
		return true
	}
	return false
}

// next moves one frame on and reports whether it moved.
func (g *glide) next() bool {
	difference := g.to - g.now
	if difference == 0 {
		return false
	}
	if g.frame++; g.frame%glideStep != 0 {
		return false
	}
	if g.now += 0.001 * glideStep * difference; difference < 1e-4 && difference > -1e-4 {
		g.now = g.to
	}
	return true
}

func (g *glide) frequency() float32 { return signal.Exp2(g.now) }

// swap turns a switch of a drive while its sound is out: it fades out over
// 5 ms, turns, and fades back in, as two sounds of different shapes would
// otherwise click.
type swap struct {
	now   int
	level float32
	ready bool
}

// turn returns the choice to play in this block.
func (s *swap) turn(want int) int {
	if s.level == 0 {
		s.now = want
		if !s.ready {
			s.level, s.ready = 1, true
		}
	}
	return s.now
}

// fade takes the sound out while another choice is wanted. trim, in dB, is what
// the choice that plays needs to be as loud as the others.
func (s *swap) fade(samples []float32, want int, trim float32) {
	gain, target := signal.Gain(trim), float32(1)
	if want != s.now {
		target = 0
	}
	for i := range samples {
		s.level = towards(s.level, target, 1.0/(Rate/200))
		samples[i] *= s.level * gain
	}
}

// choice returns the switch of a knob.
func choice(value float32, count int) int { return min(max(int(value+0.5), 0), count-1) }

// strike tells how much louder a pick is than what rang before it, from 0 to 1 at
// 12 dB, until the ear has got used to it. The beating of a chord does not count.
type strike struct {
	level  signal.Envelope
	calm   signal.OnePole
	before float32 // log2 of the level that the ear is used to
	pace   float32
}

func newStrike(seconds float32) strike {
	strike := strike{calm: pole(14, 1), before: -8, pace: 1 / (seconds * Rate)}
	strike.level.Times(0.002, 0.3)
	return strike
}

func (s *strike) next(sample float32) float32 {
	rise := signal.Log2(s.level.Next(sample)+0.004) - s.before
	s.before += s.pace * rise
	y, _ := s.calm.Process(min(max(0.5*rise, 0), 1))
	return y
}

// lowest leaves only the lowest note of what is played, nearly a sine, which folds
// into a clean octave. Three low-passes follow the note, which they find by how fast
// what they leave swings, and then it gets back the level of what was played.
type lowest struct {
	first, second, third signal.StateVariable
	played, swing, speed float32 // the power of all, of what they leave, and of its slope
	hertz, at            float32 // where they stand, and that as log2
	before, after        touch
	frame                int
}

func newLowest() lowest {
	lowest := lowest{at: signal.Log2(500), before: newTouch(0.003, 0.05), after: newTouch(0.003, 0.05)}
	lowest.tune()
	return lowest
}

func (l *lowest) tune() {
	l.hertz = signal.Exp2(l.at)
	l.first.Tune(l.hertz, 0.7071)
	l.second.Follow(&l.first)
	l.third.Follow(&l.first)
}

func (l *lowest) process(samples []float32) {
	const pace = 1 / (0.012 * Rate)
	for i, v := range samples {
		before := l.before.next(v)
		l.played += pace * (v*v - l.played)
		low, _, _ := l.first.Process(v)
		low, _, _ = l.second.Process(low)
		low, slope, _ := l.third.Process(low)
		l.swing += pace * (low*low - l.swing)
		slope *= l.hertz
		l.speed += pace * (slope*slope - l.speed)
		if l.frame++; l.frame%8 == 0 {
			// a little below the note; without one to 500 Hz, and up where one is that they miss
			hush, missed := float32(3e-7), 1e-4*l.played
			to := 0.5*signal.Log2((l.speed+hush*500*500+missed*1300*1300)/(l.swing+hush+missed)) - 0.3
			l.at += 0.04 * (min(max(to, 5.7), 9.7) - l.at)
			l.tune()
		}
		samples[i] = low * min((before+0.0005)/(l.after.next(low)+0.0005), 8)
	}
}
