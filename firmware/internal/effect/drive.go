package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/dsp"
)

// The knobs that the drives share, the last of each: the level, and for a
// bass above all the lows below a frequency, which stay clean, and how much of
// the clean sound is blended in.
var (
	levelParam = Param{Name: "level", Title: "Level", Unit: "dB", Min: -24, Max: 12}
	lowsParam  = Param{Name: "lows", Title: "Clean lows", Unit: "Hz", Min: 30, Max: 2000, Default: 30, Log: true}
	blendParam = Param{Name: "blend", Title: "Blend", Unit: "%", Min: 0, Max: 100}
)

func driveParams(own ...Param) []Param { return append(own, levelParam, lowsParam, blendParam) }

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
	blend     dsp.Smooth
}

// part leaves in x what to drive, and keeps the rest.
func (d *drive) part(x, p []float32) {
	if d.at.aim(p[len(p)-2]) {
		d.tune()
	}
	copy(d.low[:lag], d.low[d.last:])
	copy(d.high[:lag], d.high[d.last:])
	d.last = len(x)
	for i, v := range x {
		d.low[lag+i], d.high[lag+i] = d.parts(v)
	}
	copy(x, d.high[lag:])
}

// join puts the clean sound back beside the driven, which trim, in dB, brings
// to the level of a guitar.
func (d *drive) join(x, p []float32, trim float32) {
	p = p[len(p)-3:]
	d.out(x, p[0]+trim)
	for i, v := range x {
		b := d.blend.Next(p[2] / 100)
		x[i] = d.low[i] + b*d.high[i] + (1-b)*v
	}
}

// clipping takes a sound to four times the rate, where it clips, and back.
type clipping struct {
	quad  dsp.Quad
	wide  [4 * MaxFrames]float32
	dc    dsp.DCBlocker
	level dsp.Smooth
}

func (s *clipping) up(x []float32) []float32 {
	v := s.wide[:4*len(x)]
	s.quad.Up(v, x)
	return v
}

func (s *clipping) down(x, v []float32) { s.quad.Down(x, v) }

// out sets the level, in dB, and takes away what uneven clipping leaves
// standing.
func (s *clipping) out(x []float32, db float32) {
	level := dsp.DB(db)
	for i, v := range x {
		x[i] = s.dc.Process(v) * s.level.Next(level)
	}
}

// split parts the sound at a frequency into lows, which stay clean, and
// highs, which the drive gets: a Linkwitz-Riley crossover of fourth order,
// two Butterworth filters in a row each way, whose parts add up to the sound
// with only its phase turned. So the clean highs that blend in go through the
// same turn.
type split struct {
	first, lows, highs dsp.SVF
	at                 glide
}

func (s *split) tune() {
	hz := s.at.hz()
	s.first.Tune(hz, math.Sqrt2/2)
	s.lows.Tune(hz, math.Sqrt2/2)
	s.highs.Tune(hz, math.Sqrt2/2)
}

// parts returns the lows and the highs of a frame.
func (s *split) parts(x float32) (float32, float32) {
	if s.at.next() {
		s.tune()
	}
	l, _, h := s.first.Process(x)
	l, _, _ = s.lows.Process(l)
	_, _, h = s.highs.Process(h)
	return l, h
}

// follower follows how loud the playing is without the ripple of its waves,
// which would fold back when it turns a gain.
type follower struct {
	dsp.Envelope
	calm dsp.OnePole
}

func newFollower(attack, release float32) follower {
	f := follower{calm: onePole(25, 1)}
	f.Times(attack, release)
	return f
}

func (f *follower) next(x float32) float32 {
	y, _ := f.calm.Process(f.Next(x))
	return y
}

func filtered(x []float32, sections ...*section) {
	for _, s := range sections {
		for i, v := range x {
			x[i] = s.process(v)
		}
	}
}

// onePole returns a filter at a frequency, for a sound at times the rate.
func onePole(hz, times float32) (f dsp.OnePole) {
	f.Tune(hz / times)
	return f
}

// uneven bends a sound about a point off the middle, and so one side of it
// before the other, which makes even harmonics.
type uneven struct {
	offset
	bend dsp.Bend
}

func (u *uneven) process(v []float32, at float32) {
	u.add(v, at)
	u.bend.Process(v)
	u.take(v, dsp.Bent(u.at))
}

// offset moves a sound off the middle of a curve, and afterwards takes away
// where silence comes to rest on it, so that it may move without a thump.
type offset struct {
	at, rest float32
}

func (o *offset) add(v []float32, at float32) {
	now, step := o.at, 0.0005*at
	for i := range v {
		now = 0.9995*now + step
		v[i] += now
	}
	o.at = now
}

func (o *offset) take(v []float32, rest float32) {
	now, step := o.rest, (rest-o.rest)/float32(len(v))
	for i := range v {
		now += step
		v[i] -= now
	}
	o.rest = rest
}

// turned returns what a knob in percent makes of a range, in ratios.
func turned(percent, from, to float32) float32 {
	return from * dsp.Exp2(percent/100*dsp.Log2(to/from))
}

// glide moves a frequency in octaves, by the frame, in about 20 ms.
type glide struct {
	now, to float32 // log2 Hz
	ready   bool
}

// aim sets where it glides to, and reports whether it moved there at once.
func (g *glide) aim(hz float32) bool {
	g.to = float32(math.Log2(float64(hz)))
	if !g.ready {
		g.now, g.ready = g.to, true
		return true
	}
	return false
}

// next moves one frame on and reports whether it moved.
func (g *glide) next() bool {
	d := g.to - g.now
	if d == 0 {
		return false
	}
	if d < 1e-4 && d > -1e-4 {
		g.now = g.to
	} else {
		g.now += 0.001 * d
	}
	return true
}

func (g *glide) hz() float32 { return float32(math.Exp2(float64(g.now))) }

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
func (s *swap) fade(x []float32, want int, trim float32) {
	gain, target := dsp.DB(trim), float32(1)
	if want != s.now {
		target = 0
	}
	for i := range x {
		s.level = towards(s.level, target, 1.0/(Rate/200))
		x[i] *= s.level * gain
	}
}

// choice returns the switch of a knob.
func choice(v float32, n int) int { return min(max(int(v+0.5), 0), n-1) }
