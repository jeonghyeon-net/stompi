package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/dsp"
)

// The knobs that the drives share, for a bass above all: the lows below a
// frequency stay clean, and some of the clean sound may be blended in.
var (
	lowsParam  = Param{Name: "lows", Title: "Clean lows", Unit: "Hz", Min: 20, Max: 300, Default: 20, Log: true}
	blendParam = Param{Name: "blend", Title: "Blend", Unit: "%", Min: 0, Max: 100}
	levelParam = Param{Name: "level", Title: "Level", Unit: "dB", Min: -24, Max: 12}
)

// split parts the sound at a frequency into lows, which stay clean, and
// highs, which the drive gets: a Linkwitz-Riley crossover of fourth order,
// two Butterworth filters in a row each way, whose parts add up to the sound
// with only its phase turned. So the clean highs that blend in go through the
// same turn.
type split struct {
	first, low, high dsp.SVF
	at               glide
	blend, level     dsp.Smooth
}

func (s *split) aim(hz, blend, level float32) (float32, float32) {
	b, l := blend/100, dsp.DB(level)
	if s.at.aim(hz) {
		s.tune()
		s.blend.Value, s.level.Value = b, l
	}
	return b, l
}

func (s *split) tune() {
	hz := s.at.hz()
	s.first.Tune(hz, math.Sqrt2/2)
	s.low.Tune(hz, math.Sqrt2/2)
	s.high.Tune(hz, math.Sqrt2/2)
}

// parts returns the lows and the highs of a frame.
func (s *split) parts(x float32) (float32, float32) {
	if s.at.next() {
		s.tune()
	}
	l, _, h := s.first.Process(x)
	l, _, _ = s.low.Process(l)
	_, _, h = s.high.Process(h)
	return l, h
}

// join puts the lows back with the driven highs and the blend of clean ones.
func (s *split) join(low, high, driven, blend, level float32) float32 {
	b := s.blend.Next(blend)
	return low + b*high + (1-b)*driven*s.level.Next(level)
}

// glide moves a frequency in octaves, by the frame, in about 10 ms.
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
		g.now += 0.002 * d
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

// next moves one frame towards a choice and returns the choice to play, the
// level to play it at, and whether it has just changed.
func (s *swap) next(want int) (int, float32, bool) {
	const step = 1.0 / (Rate / 200)
	if !s.ready {
		s.now, s.level, s.ready = want, 1, true
		return want, 1, true
	}
	changed := false
	if want != s.now {
		s.level -= step
		if s.level <= 0 {
			s.level, s.now, changed = 0, want, true
		}
	} else if s.level < 1 {
		s.level = min(s.level+step, 1)
	}
	return s.now, s.level, changed
}

// choice returns the switch of a knob.
func choice(v float32, n int) int { return min(max(int(v+0.5), 0), n-1) }
