package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/gentle"
	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "impulse-response-reverb", Title: "Impulse Response Reverb", Group: "reverb",
		About: "A real room, plate or spring captured as an impulse response",
		Files: "impulses",
		New:   func() Block { return wide(&place{}) },
		Params: []Param{
			mixKnob(35),
			preKnob(0),
			{Name: "size", Title: "Size", Unit: "%", Min: 50, Max: 200, Default: 100, Log: true},
			{Name: "decay", Title: "Decay", Unit: "%", Min: 10, Max: 150, Default: 100, Log: true},
			{Name: "attack", Title: "Attack", Unit: "ms", Max: 500},
			lowKnob(30),
			highKnob(16000),
			{Name: "width", Title: "Width", Unit: "%", Max: 200, Default: 100},
			percentKnob("duck", "Duck", 0, 0),
			{Name: "level", Title: "Level", Unit: "dB", Min: -24, Max: 12},
			switchKnob("direction", "Direction", 0, "forwards", "backwards"),
		}})
}

// place plays the sound in a place that an impulse response was taken of, in
// stereo. Its size makes the response longer and deeper, like a tape at another
// speed, and its decay bends the way it dies away. Neither makes it louder.
type place struct {
	responses
	started   bool
	line      [2]*signal.Ring
	at        float32 // frames of the pre-delay
	low, high [2]section
	level     float32 // of the sound that ducks the reverb
	wet, dry  ease
	width     ease
	out       [2][MaxFrames]float32
}

func (s *place) Load(_ string, data []byte) error {
	for i := range s.line {
		s.line[i] = signal.NewRing(Rate / 4)
	}
	return s.load(data, placeRecipe)
}

var placeRecipe = &recipe{
	sides: 2,
	knobs: []int{2, 3, 4, 10}, // size, decay, attack and direction
	room: func(taps int) (least, most int) {
		if taps > long {
			return taps, 2 * taps
		}
		return 2 * taps, 2 * taps // so that nothing is missing when its size grows
	},
	taps: func(taps int, p shape) int { return int(float64(taps) / (100 / float64(p[0]))) },
	make: func(h []float32, p shape, file *impulse) []float32 {
		loud := energyOf(h)
		h = signal.Resample(h, 100/float64(p[0]))
		// what falls by 60 dB in dying falls so in p[1] percent of it
		slope := math.Log(1000) / (file.dying * float64(p[0]) / 100) * (1 - 100/float64(p[1]))
		attack, at := p[2]*Rate/1000, 0
		for part := range gentle.Pieces(h) {
			for i := range part {
				part[i] *= float32(math.Exp(min(slope*float64(at), 3.5))) // +30 dB at most, for its noise
				if t := float32(at) / attack; t < 1 {
					part[i] *= curve(t)
				}
				at++
			}
		}
		if choice(p[3], 2) == 1 {
			at = len(h)
			for part := range gentle.Pieces(h[:len(h)/2]) {
				for i := range part {
					at--
					part[i], h[at] = h[at], part[i]
				}
			}
		}
		if now := energyOf(h); now > 0 {
			g := float32(math.Sqrt(loud / now))
			for part := range gentle.Pieces(h) {
				for i := range part {
					part[i] *= g
				}
			}
		}
		return h
	},
}

func energyOf(h []float32) (sum float64) {
	for part := range gentle.Pieces(h) {
		for _, v := range part {
			sum += float64(v) * float64(v)
		}
	}
	return sum
}

// decay returns the frames in which a response dies away by 60 dB, from when
// the energy that is still to come has fallen by 5 dB and by 25.
func decay(h []float32) float64 {
	all := energyOf(h)
	left, from := all, 0
	for i, v := range h {
		if left > 0.316*all {
			from = i
		}
		if left < 0.00316*all {
			return 3 * float64(i-from+1)
		}
		left -= float64(v) * float64(v)
	}
	return 3 * float64(len(h)-from)
}

func (s *place) ProcessStereo(l, r, p []float32, _ *Context) {
	if s.file == nil {
		return
	}
	n := len(l)
	s.turn(p, n)
	to := max(p[1]*Rate/1000, 2)
	if !s.started {
		s.at, s.started = to, true
	}
	to = s.at + min(max(to-s.at, -0.25*float32(n)), 0.25*float32(n))
	for i, x := range [2][]float32{l, r} {
		out := s.out[i][:n]
		s.line[i].Write(x)
		if p[1] == 0 && s.at == to {
			copy(out, x)
		} else {
			s.line[i].Read(out, s.at, to)
		}
	}
	s.at = to
	s.convolve(s.out[0][:n], s.out[1][:n])
	for i := range s.out {
		out := s.out[i][:n]
		s.low[i].aim(signal.HighPass, p[5], math.Sqrt2/2, 0)
		s.high[i].aim(signal.LowPass, p[6], math.Sqrt2/2, 0)
		s.low[i].filter(out, true)
		s.high[i].filter(out, true)
	}
	wet, dry := balance(p[0])
	wet *= signal.Gain(p[9])
	width, duck := p[7]/100, p[8]/100*12
	for i := range l {
		v := louder(l[i], r[i])
		k := float32(1.0 / (0.25 * Rate))
		if v > s.level {
			k = 1.0 / (0.005 * Rate)
		}
		s.level += k * (v - s.level)
		a, b := s.out[0][i], s.out[1][i]
		mid, side := 0.5*(a+b), 0.5*(a-b)*s.width.next(width)
		g, d := s.wet.next(wet)/(1+duck*s.level), s.dry.next(dry)
		l[i] = d*l[i] + g*(mid+side)
		r[i] = d*r[i] + g*(mid-side)
	}
}
