package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "stutter", Title: "Stutter", Group: "delay",
		About: "Catches a moment and fires it like a machine gun",
		New:   newStutter, Parameters: []Parameter{
			{Name: "time", Title: "Time", Unit: "ms", Min: 40, Max: 1000, Default: 160, Log: true},
			sweepSync,
			switchKnob("mode", "Mode", 0, "repeat", "reverse", "ratchet", "fall"),
			switchKnob("repeats", "Repeats", 3, "1", "2", "3", "5", "7", "15"),
			percentKnob("gate", "Gate", 10, 75),
			percentKnob("fade", "Fade", 0, 6),
			percentKnob("mix", "Mix", 0, 100),
		}})
}

var repeats = [6]int{1, 2, 3, 5, 7, 15}

// stutter lets a slice of the sound through and then plays it again a number of
// times in place of what comes in, over and over. The first note after a rest
// starts a slice.
type stutter struct {
	line   *signal.Delay
	slice  int // frames that the line has of the slice
	at     int // frames into the slice or into its repeat
	round  int // 0 while the slice is taken
	quiet  int // frames since the last sound came in
	length int
	long   int // from one start of a repeat to the next
	open   int // how much of that is heard
	speed  float32
	swells bool // as a sound that is turned around does
	level  float32
	dry    signal.Smooth
	wet    signal.Smooth
}

const edge = Rate / 400 // frames that a slice fades in and out over

func newStutter() Block {
	return &stutter{line: newLine(1), round: 99, dry: signal.Smooth{Value: 0.5}, wet: signal.Smooth{Value: 0.5}}
}

func (s *stutter) Process(samples, knobs []float32, context *Context) {
	length, last := int(noteTime(knobs[0], knobs[1], context)), repeats[choice(knobs[3], len(repeats))]
	mix := knobs[6] / 100
	dry, wet := s.levels(mix)
	for i, in := range samples {
		if s.quiet++; in > 0.003 || in < -0.003 {
			if s.quiet > s.length*(last+1) {
				s.at, s.round = s.length, 99
			}
			s.quiet = 0
		}
		if s.at >= s.length {
			if s.at, s.round = 0, s.round+1; s.round > last {
				s.round = 0
			}
			s.start(length, knobs)
			dry, wet = s.levels(mix)
		}
		output := in
		if s.round == 0 {
			s.line.Write(in)
			s.slice = s.at + 1
		} else {
			from := float32(s.at%s.long) * s.speed
			if s.speed < 0 {
				from += float32(s.slice)
			}
			output = ago(s.line, float32(s.slice)-from)
		}
		n := s.at % s.long
		if s.swells {
			output *= 1.6 * float32(n) / float32(s.open)
		}
		output *= s.level * curve(min(float32(max(min(n, s.open-n, s.length-s.at), 0))/edge, 1))
		s.at++
		samples[i] = s.dry.Next(dry)*in + s.wet.Next(wet)*signal.Bound(output)
	}
}

// levels returns those of the dry and the wet sound. While a slice is taken both
// are the same sound, and its repeats are not.
func (s *stutter) levels(mix float32) (dry, wet float32) {
	if s.round == 0 {
		return 1 - mix, mix
	}
	return equal(mix)
}

// start sets the next slice or repeat up, so that no knob moves within one.
func (s *stutter) start(length int, knobs []float32) {
	// a longer one has to wait until the next slice is taken
	if s.round == 0 || length < s.length {
		s.length = length
	}
	s.long, s.speed, s.swells = s.length, 1, false
	s.level = float32(math.Pow(1-float64(knobs[5]/100), float64(s.round)))
	if s.round > 0 {
		s.level *= 1.5 // it is cut short
		switch choice(knobs[2], 4) {
		case 1:
			s.speed, s.swells = -1, true
		case 2: // each repeat splits in two, then four, then eight
			s.long = max(s.length>>min(s.round, 3), Rate/40)
		case 3: // each is a fourth lower
			s.speed = float32(math.Pow(0.75, float64(s.round)))
		}
	}
	s.open = max(int(knobs[4]/100*float32(s.long)), 2*edge)
}
