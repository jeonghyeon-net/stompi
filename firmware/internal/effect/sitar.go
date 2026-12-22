package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "sitar", Title: "Sitar", Group: "filter",
		About: "Buzzing strings with others ringing along",
		New:   func() Block { return wide(newSitar()) },
		Params: []Param{
			percentKnob("buzz", "Buzz", 0, 60),
			hzKnob("bridge", "Bridge", 800, 6000, 2500),
			noteParam,
			switchKnob("scale", "Scale", 0, "major", "minor", "drone"),
			percentKnob("strings", "Strings", 0, 70),
			{Name: "decay", Title: "Decay", Unit: "s", Min: 0.2, Max: 12, Default: 5, Log: true},
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// scales are the half steps of the six strings below the frets.
var scales = [3][6]float32{{0, 4, 7, 9, 12, 16}, {0, 3, 7, 10, 12, 15}, {-12, 0, 7, 12, 19, 24}}

// sitar lets a string buzz against a flat bridge: only the top of each wave
// touches it, which makes a spray of harmonics, and what is heard of them
// slides down as the note dies away. Six more strings lie below, tuned to a
// scale, and resonator with every note that is in it.
type sitar struct {
	follower
	strings                 [6]resonator
	retune                  retune
	low                     signal.OnePole
	soft                    signal.OnePole
	nasal                   signal.StateVariable
	buzz, at, in, gain, wet signal.Smooth
}

func newSitar() *sitar {
	s := &sitar{follower: newFollower(), buzz: signal.Smooth{Value: 0.6}, at: signal.Smooth{Value: 2500},
		gain: signal.Smooth{Value: 0.7}, wet: signal.Smooth{Value: 1}}
	s.low.Tune(80)
	s.soft.Tune(3000)
	s.times(1, 200)
	for i := range s.strings {
		s.strings[i] = newResonator()
	}
	return s
}

// bridge is what the bridge adds to a wave whose top is near 1.
func bridge(x float32) float32 {
	x = min(max(x-0.35, 0), 1)
	return x * x * (3 - 2*x)
}

func (s *sitar) aim(p []float32) {
	for i := range s.strings {
		s.strings[i].aim(p[5], 7000)
	}
}

func (s *sitar) ProcessStereo(l, r, p []float32, _ *Context) {
	want := choice(p[2], 12) + 12*choice(p[3], 3)
	s.aim(p)
	in := 0.7 * float32(math.Sqrt(float64(1-s.strings[0].want)))
	for i := range l {
		now, up, changed := s.retune.next(want)
		if changed {
			for j, half := range scales[now/12] {
				s.strings[j].tune(c2 + 1 + (float32(now%12)+half)/12)
			}
			s.aim(p)
		}
		x := 0.5 * (l[i] + r[i])
		level := s.next(x)
		y, _ := s.soft.Process(x)
		y = level * bridge(2*y/(level+0.002))
		// two octaves down for each 48 dB
		slide := float32(math.Sqrt(math.Sqrt(float64(level) + 1e-4)))
		s.nasal.Tune(1.6*s.at.Next(p[1])*slide, 3)
		_, band, high := s.nasal.Process(y)
		y = s.buzz.Next(p[0]/100) * (1.5*band + 0.7*high)
		_, pluck := s.low.Process((x + y) * s.in.Next(in))
		var out [2]float32
		for j := range s.strings {
			out[j&1] += s.strings[j].next(pluck, 1)
		}
		gain, wet := 1.4*up*s.gain.Next(p[4]/100), s.wet.Next(p[6]/100)
		l[i] = blend(l[i], 0.3*l[i]+0.6*y+gain*signal.Tanh(out[0]+0.4*out[1]), wet)
		r[i] = blend(r[i], 0.3*r[i]+0.6*y+gain*signal.Tanh(out[1]+0.4*out[0]), wet)
	}
}
