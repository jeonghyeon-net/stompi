package effect

import (
	"fmt"
	"math"
	"strconv"

	"github.com/jeonghyeon-net/stompi/firmware/internal/dsp"
)

// centres are the centres of the bands of the graphic EQ, in octaves from the
// weight of the lowest strings to the air above the highest.
var centres = [...]float32{80, 160, 320, 640, 1250, 2500, 5000, 10000}

func init() {
	params := make([]Param, 0, len(centres)+1)
	for i, hz := range centres {
		title := fmt.Sprint(hz)
		if hz >= 1000 {
			title = fmt.Sprint(hz/1000, "k")
		}
		params = append(params, Param{Name: "band" + strconv.Itoa(i+1), Title: title, Unit: "dB", Min: -15, Max: 15})
	}
	params = append(params, Param{Name: "level", Title: "Level", Unit: "dB", Min: -12, Max: 12})
	register(&Kind{Name: "eq", Title: "Graphic EQ", Group: "eq",
		About:  "Eight sliders from the lowest string to the air",
		Params: params, New: func() Block { return &graphic{level: dsp.Smooth{Value: 1}} }})
}

// graphic is bells an octave wide, of constant Q, above a shelf that takes all
// the lows.
type graphic struct {
	bands [len(centres)]section
	level dsp.Smooth
}

func (g *graphic) Process(x, p []float32, _ *Context) {
	g.bands[0].aim(lowShelf, 1.4*centres[0], 0.7071, p[0])
	for i := 1; i < len(g.bands); i++ {
		g.bands[i].aim(bell, centres[i], 1.4, p[i])
	}
	level := dsp.DB(p[len(centres)])
	for i := range x {
		y := x[i]
		for b := range g.bands {
			y = g.bands[b].process(y)
		}
		x[i] = y * g.level.Next(level)
	}
}

type shape int

const (
	bell shape = iota
	lowShelf
	highShelf
	lowPass
	highPass
)

// section is a filter of second order: a state variable filter integrated
// by trapezoids, whose outputs are mixed into each shape, after Andrew
// Simper, "Solving the continuous SVF equations using trapezoidal
// integration and equivalent currents" (Cytomic, 2013). Its responses are
// those of Robert Bristow-Johnson's cookbook, and it stays quiet while its
// settings move, so they glide: the frequency and the Q in octaves, the gain
// in dB, each by the frame.
type section struct {
	shape      shape
	now, to    [3]float32 // log2 Hz, log2 Q, dB
	moving     bool
	ready      bool
	a1, a2, a3 float32
	m0, m1, m2 float32
	s1, s2     float32
}

// aim sets where the section glides to; the first time it goes there at once.
func (s *section) aim(shape shape, hz, q, db float32) {
	s.shape = shape
	s.to = [3]float32{float32(math.Log2(float64(hz))), float32(math.Log2(float64(q))), db}
	if !s.ready {
		s.now, s.ready = s.to, true
		s.tune()
	}
	s.moving = s.now != s.to
}

func (s *section) tune() {
	g := float64(dsp.Tan(math.Pi * min(float32(math.Exp2(float64(s.now[0]))), 0.49*Rate) / Rate))
	k := 1 / math.Exp2(float64(s.now[1]))
	a := math.Pow(10, float64(s.now[2])/40)
	m0, m1, m2 := 1.0, 0.0, 0.0
	switch s.shape {
	case bell:
		k /= a
		m1 = k * (a*a - 1)
	case lowShelf:
		g /= math.Sqrt(a)
		m1, m2 = k*(a-1), a*a-1
	case highShelf:
		g *= math.Sqrt(a)
		m0, m1, m2 = a*a, k*(1-a)*a, 1-a*a
	case lowPass:
		m0, m2 = 0, 1
	case highPass:
		m1, m2 = -k, -1
	}
	a1 := 1 / (1 + g*(g+k))
	s.a1, s.a2, s.a3 = float32(a1), float32(g*a1), float32(g*g*a1)
	s.m0, s.m1, s.m2 = float32(m0), float32(m1), float32(m2)
}

func (s *section) process(x float32) float32 {
	if s.moving {
		done := true
		for i := range s.now {
			s.now[i] += 0.002 * (s.to[i] - s.now[i])
			if d := s.to[i] - s.now[i]; d > 1e-3 || d < -1e-3 {
				done = false
			}
		}
		if done {
			s.now, s.moving = s.to, false
		}
		s.tune()
	}
	v3 := x - s.s2
	v1 := s.a1*s.s1 + s.a2*v3
	v2 := s.s2 + s.a2*s.s1 + s.a3*v3
	s.s1, s.s2 = 2*v1-s.s1, 2*v2-s.s2
	return s.m0*x + s.m1*v1 + s.m2*v2
}
