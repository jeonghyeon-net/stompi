package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/gentle"
	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "impulse-response-reverb", Title: "Impulse Response Reverb", Group: "reverb",
		About: "Real rooms and plates as impulse responses",
		Files: "impulses",
		New:   func() Block { return wide(&impulseResponseReverb{}) },
		Parameters: []Parameter{
			mixKnob(25),
			{Name: "pre-delay", Title: "Pre-delay", Unit: "ms", Max: 250},
			Parameter{Name: "size", Title: "Size", Unit: "%", Min: 50, Max: 200, Default: 100, Log: true}.heavy(),
			Parameter{Name: "decay", Title: "Decay", Unit: "%", Min: 10, Max: 150, Default: 100, Log: true}.heavy(),
			Parameter{Name: "attack", Title: "Attack", Unit: "ms", Max: 500}.heavy(),
			lowKnob(30),
			{Name: "high", Title: "High cut", Unit: "Hz", Min: 1000, Max: 16000, Default: 16000, Log: true},
			{Name: "width", Title: "Width", Unit: "%", Max: 200, Default: 100},
			percentKnob("duck", "Duck", 0, 0),
			{Name: "level", Title: "Level", Unit: "dB", Min: -24, Max: 12},
			switchKnob("direction", "Direction", 0, "forwards", "backwards").heavy(),
		}})
}

// impulseResponseReverb plays the sound in a place that an impulse response was
// taken of, in stereo. Its size makes the response longer and deeper, like a
// tape at another speed, and its decay bends the way it dies away. Neither
// makes it louder.
type impulseResponseReverb struct {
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

func (s *impulseResponseReverb) Load(_ string, data []byte) error {
	for i := range s.line {
		s.line[i] = signal.NewRing(Rate / 4)
	}
	return s.load(data, impulseResponseReverbRecipe)
}

var impulseResponseReverbRecipe = &recipe{
	sides: 2,
	knobs: []int{2, 3, 4, 10}, // size, decay, attack and direction
	room: func(taps int) (least, most int) {
		if taps > long {
			return taps, 2 * taps
		}
		return 2 * taps, 2 * taps // so that nothing is missing when its size grows
	},
	taps: func(taps int, knobs shape) int { return int(float64(taps) / (100 / float64(knobs[0]))) },
	make: func(response []float32, knobs shape, file *impulse) []float32 {
		loud := bodyOf(response)
		response = signal.Resample(response, 100/float64(knobs[0]))
		// what falls by 60 dB in dying falls so in as many percent of it as its
		// decay is
		slope := math.Log(1000) / (file.dying * float64(knobs[0]) / 100) * (1 - 100/float64(knobs[1]))
		attack, at := knobs[2]*Rate/1000, 0
		for part := range gentle.Pieces(response) {
			for i := range part {
				part[i] *= float32(math.Exp(min(slope*float64(at), 3.5))) // +30 dB at most, for its noise
				if t := float32(at) / attack; t < 1 {
					part[i] *= curve(t)
				}
				at++
			}
		}
		if choice(knobs[3], 2) == 1 {
			at = len(response)
			for part := range gentle.Pieces(response[:len(response)/2]) {
				for i := range part {
					at--
					part[i], response[at] = response[at], part[i]
				}
			}
		}
		if now := bodyOf(response); now > 0 {
			g := float32(math.Sqrt(loud / now))
			for part := range gentle.Pieces(response) {
				for i := range part {
					part[i] *= g
				}
			}
		}
		return response
	},
}

func energyOf(response []float32) (sum float64) {
	for part := range gentle.Pieces(response) {
		for _, v := range part {
			sum += float64(v) * float64(v)
		}
	}
	return sum
}

// bodyOf is the energy of a response where a guitar has its own, around 250 Hz:
// another size moves the rest of it to where nothing sounds.
func bodyOf(response []float32) (sum float64) {
	var filter signal.StateVariable
	filter.Tune(250, 0.4)
	for part := range gentle.Pieces(response) {
		for _, v := range part {
			_, band, _ := filter.Process(v)
			sum += float64(band) * float64(band)
		}
	}
	return sum
}

// decay returns the frames in which a response dies away by 60 dB, from when
// the energy that is still to come has fallen by 5 dB and by 25.
func decay(response []float32) float64 {
	all := energyOf(response)
	left, from := all, 0
	for i, value := range response {
		if left > 0.316*all {
			from = i
		}
		if left < 0.00316*all {
			return 3 * float64(i-from+1)
		}
		left -= float64(value) * float64(value)
	}
	return 3 * float64(len(response)-from)
}

// works leaves out the width while a file of one channel plays a sound of one.
func (s *impulseResponseReverb) works(knob int, stereo bool, _ func(int) float32) bool {
	return s.file != nil && (knob != 7 || stereo || len(s.file.channels) > 1)
}

func (s *impulseResponseReverb) ProcessStereo(left, right, knobs []float32, _ *Context) {
	if s.file == nil {
		return
	}
	count := len(left)
	s.turn(knobs, count)
	to := max(knobs[1]*Rate/1000, 2)
	if !s.started {
		s.at, s.started = to, true
	}
	to = s.at + min(max(to-s.at, -0.25*float32(count)), 0.25*float32(count))
	for i, samples := range [2][]float32{left, right} {
		out := s.out[i][:count]
		s.line[i].Write(samples)
		if knobs[1] == 0 && s.at == to {
			copy(out, samples)
		} else {
			s.line[i].Read(out, s.at, to)
		}
	}
	s.at = to
	s.convolve(s.out[0][:count], s.out[1][:count])
	for i := range s.out {
		out := s.out[i][:count]
		s.low[i].aim(signal.HighPass, knobs[5], math.Sqrt2/2, 0)
		s.high[i].aim(signal.LowPass, knobs[6], math.Sqrt2/2, 0)
		s.low[i].filter(out, knobs[5] > 30)
		s.high[i].filter(out, knobs[6] < 16000)
	}
	// up to the middle the room comes to the guitar, and from there on the guitar goes
	wet, dry := min(knobs[0]/50, 1), min(2-knobs[0]/50, 1)
	wet *= signal.Gain(knobs[9])
	width, duck := knobs[7]/100, knobs[8]/100*12
	for i := range left {
		value := louder(left[i], right[i])
		k := float32(1.0 / (0.25 * Rate))
		if value > s.level {
			k = 1.0 / (0.005 * Rate)
		}
		s.level += k * (value - s.level)
		a, b := s.out[0][i], s.out[1][i]
		middle, side := 0.5*(a+b), 0.5*(a-b)*s.width.next(width)
		g, d := s.wet.next(wet)/(1+duck*s.level), s.dry.next(dry)
		left[i] = d*left[i] + g*(middle+side)
		right[i] = d*right[i] + g*(middle-side)
	}
}
