package effect

import (
	"fmt"
	"strconv"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// centres are the centres of the bands of the graphic equalizer, in octaves from the
// weight of the lowest strings to the air above the highest.
var centres = [...]float32{80, 160, 320, 640, 1250, 2500, 5000, 10000}

// smile is how the sliders stand at first: big lows, big highs and hollow between.
var smile = [len(centres)]float32{8, 5, -4, -11, -9, 2, 5, 6}

func init() {
	parameters := make([]Parameter, 0, len(centres)+1)
	for i, frequency := range centres {
		title := fmt.Sprint(frequency)
		if frequency >= 1000 {
			title = fmt.Sprint(frequency/1000, "k")
		}
		parameters = append(parameters, Parameter{Name: "band" + strconv.Itoa(i+1), Title: title, Unit: "dB", Min: -16, Max: 16, Default: smile[i]})
	}
	parameters = append(parameters, Parameter{Name: "level", Title: "Level", Unit: "dB", Min: -12, Max: 5, Default: -4})
	register(&Kind{Name: "graphic-equalizer", Title: "Graphic Equalizer", Group: "equalizer",
		About:      "Eight sliders from the lowest string to the air",
		Parameters: parameters, New: func() Block { return &graphic{level: signal.Smooth{Value: 1}} }})
}

// graphic is bells an octave wide, of constant Q, between two shelves that take all
// the lows and all the air.
type graphic struct {
	bands [len(centres)]section
	level signal.Smooth
}

func (g *graphic) Process(samples, knobs []float32, _ *Context) {
	g.bands[0].aim(signal.LowShelf, 1.4*centres[0], 0.7071, knobs[0])
	last := len(centres) - 1
	for i := 1; i < last; i++ {
		g.bands[i].aim(signal.Bell, centres[i], 1.4, knobs[i])
	}
	g.bands[last].aim(signal.HighShelf, 0.4*centres[last], 0.7071, knobs[last])
	bands := &g.bands
	filtered(samples, &bands[0], &bands[1], &bands[2], &bands[3], &bands[4], &bands[5], &bands[6], &bands[7])
	g.level.Scale(samples, signal.Gain(knobs[len(centres)]))
	picked(samples)
}

// section is a signal.Section whose settings glide: the frequency and the Q in
// octaves, the gain in dB.
type section struct {
	signal.Section
	shape   signal.Shape
	knobs   [3]float32
	now, to [3]float32 // log2 Hz, log2 Q, dB
	moving  bool
	ready   bool
	open    [2]float32 // how much it lets everything through, from 0 to 1, now and soon
}

// opened is a curve on its way to what lets everything through, with the same states.
func (s *section) opened(curve signal.Curve) signal.Curve {
	for i, through := range [3]float32{1} {
		curve[i] += s.open[0] * (through - curve[i])
	}
	return curve
}

// cut runs a low or a high cut over a block. At the end of its knob it is open and
// rests; from there it begins anew, as what it heard long ago would click.
func (s *section) cut(samples []float32, shape signal.Shape, frequency float32, open bool) {
	to := float32(0)
	if open {
		to = 1
	}
	switch rests := s.ready && !s.moving && s.open[0] == 1; {
	case !s.ready:
		s.open = [2]float32{to, to}
	case rests && open:
		return
	case rests:
		s.Section = signal.Section{}
		s.Set(s.opened(s.shape.At(signal.Exp2(s.now[0]), signal.Exp2(s.now[1]), s.now[2])))
	}
	if s.open[1] != to {
		s.open[1], s.moving = to, true
	}
	s.aim(shape, frequency, 0.70710678, 0)
	filtered(samples, s)
}

// aim sets where the section glides to; the first time it goes there at once.
func (s *section) aim(shape signal.Shape, frequency, quality, decibels float32) {
	knobs := [3]float32{frequency, quality, decibels}
	if s.ready && knobs == s.knobs {
		return
	}
	s.shape, s.knobs = shape, knobs
	s.to = [3]float32{signal.Log2(frequency), signal.Log2(quality), decibels}
	if s.moving = s.ready; !s.ready {
		s.now, s.ready = s.to, true
		s.Set(s.opened(shape.At(frequency, quality, decibels)))
	}
}

// glide moves the settings on by some frames.
func (s *section) glide(frames int) {
	part := settle(0.002, frames)
	s.moving = false
	for i := range s.now {
		s.now[i] += part * (s.to[i] - s.now[i])
		if d := s.to[i] - s.now[i]; d > 1e-3 || d < -1e-3 {
			s.moving = true
		}
	}
	s.open[0] += part * (s.open[1] - s.open[0])
	if d := s.open[1] - s.open[0]; d > 1e-3 || d < -1e-3 {
		s.moving = true
	}
	if !s.moving {
		s.now, s.open[0] = s.to, s.open[1]
	}
	s.Move(s.opened(s.shape.At(signal.Exp2(s.now[0]), signal.Exp2(s.now[1]), s.now[2])), frames)
}

// filtered runs a block through sections, whose curves go on in a straight line
// for at most a slab.
func filtered(samples []float32, sections ...*section) {
	var all [14]*signal.Section
	for i, section := range sections {
		all[i] = &section.Section
	}
	for len(samples) > 0 {
		count := min(slab, len(samples))
		for _, section := range sections {
			if section.moving {
				section.glide(count)
			}
		}
		signal.Filter(samples[:count], all[:len(sections)]...)
		samples = samples[count:]
	}
}
