package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "sitar", Title: "Sitar", Group: "filter",
		About: "Buzzing strings with others ringing along",
		New:   func() Block { return wide(newSitar()) },
		Parameters: []Parameter{
			percentKnob("buzz", "Buzz", 0, 80),
			frequencyKnob("bridge", "Bridge", 800, 6000, 2500),
			noteParameter.with("scale", 0, 1, 2),
			switchKnob("scale", "Scale", 3, "major", "minor", "drone", "every note"),
			percentKnob("strings", "Strings", 0, 70),
			{Name: "decay", Title: "Decay", Unit: "s", Min: 0.2, Max: 12, Default: 6, Log: true},
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// scales are the half steps of the strings below the frets. With every note
// they ring in any key.
var scales = [4][]float32{{4, 0, 16, 7, 12, 9}, {3, 0, 15, 7, 12, 10}, {-12, 0, 7, 12, 19, 24}, {0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}}

// sitar lets a string buzz against a flat bridge: only the top of each wave
// touches it, which makes a spray of harmonics, and what is heard of them
// slides down as the note dies away. More strings lie below, tuned to a
// scale, and ring with every note that is in it. The stroke brushes those of a scale too,
// so that all of it is heard, whatever is played.
type sitar struct {
	follower
	strings                 [12]resonator
	retune                  retune
	struck                  struck
	noise                   drift
	low                     signal.OnePole
	soft                    signal.OnePole
	nasal                   signal.StateVariable
	buzz, at, in, gain, wet signal.Smooth
}

func newSitar() *sitar {
	sitar := &sitar{follower: newFollower(), struck: newStruck(), noise: drift{seed: 5}, buzz: signal.Smooth{Value: 0.8}, at: signal.Smooth{Value: 2500},
		gain: signal.Smooth{Value: 0.32}, wet: signal.Smooth{Value: 1}}
	sitar.low.Tune(80)
	sitar.soft.Tune(3000)
	sitar.times(1, 200)
	for i := range sitar.strings {
		sitar.strings[i] = newResonator()
	}
	return sitar
}

// weights make all of them as loud.
var weights = [len(scales)]float32{1.3, 0.8, 0.7, 1}

// bridge is what the bridge adds to a wave whose top is near 1.
func bridge(sample float32) float32 {
	sample = min(max(sample-0.35, 0), 1)
	return sample * sample * (3 - 2*sample)
}

func (s *sitar) aim(knobs []float32) {
	for i := range s.strings {
		s.strings[i].aim(knobs[5], 16000)
	}
}

func (s *sitar) ProcessStereo(left, right, knobs []float32, _ *Context) {
	want := 12 * choice(knobs[3], 4)
	if want < 36 {
		want += choice(knobs[2], 12)
	}
	s.aim(knobs)
	in := 0.7 * float32(math.Sqrt(float64(1-s.strings[0].want)))
	ring := knobs[4] / 100
	ring *= 0.55 * float32(math.Sqrt(float64(ring)))
	for i := range left {
		now, up, changed := s.retune.next(want)
		if changed {
			for j, half := range scales[now/12] {
				s.strings[j].tune(c2 + 1 + (float32(now%12)+half)/12)
			}
			s.aim(knobs)
		}
		sample := 0.5 * (left[i] + right[i])
		level := s.next(sample)
		output, _ := s.soft.Process(sample)
		output = level * bridge(2*output/(level+0.002))
		// two octaves down for each 48 dB
		slide := float32(math.Sqrt(math.Sqrt(float64(level) + 1e-4)))
		s.nasal.Tune(1.6*s.at.Next(knobs[1])*slide, 3)
		_, band, high := s.nasal.Process(output)
		output = s.buzz.Next(knobs[0]/100) * (1.5*band + 0.7*high)
		_, pluck := s.low.Process((sample + output) * s.in.Next(in))
		since, scratch := s.struck.next(sample)-Rate/100, 2*s.noise.random()-1 // once it is known how hard
		var out [2]float32
		for j := range scales[now/12] {
			in, back := pluck, float32(1)
			if part := float32(since) / s.strings[j].period; now < 36 && part >= 0 && part < 1 {
				in, back = in+level*(1-2*part+0.5*scratch), 0.5
			}
			out[j&1] += s.strings[j].next(in, back)
		}
		gain, wet := up*s.gain.Next(ring)*weights[now/12], s.wet.Next(knobs[6]/100)
		left[i] = blend(left[i], bounded(0.42*left[i]+0.6*output+gain*signal.Tanh(out[0]+0.4*out[1]), 0.3, 0.75), wet)
		right[i] = blend(right[i], bounded(0.42*right[i]+0.6*output+gain*signal.Tanh(out[1]+0.4*out[0]), 0.3, 0.75), wet)
	}
}
