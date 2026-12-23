package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "stutter", Title: "Stutter", Group: "delay",
		About: "Catches a moment and fires it like a machine gun",
		New:   newStutter, Parameters: []Parameter{
			{Name: "time", Title: "Time", Unit: "ms", Min: 40, Max: 1000, Default: 110, Log: true},
			sweepSync,
			switchKnob("mode", "Mode", 0, "repeat", "reverse", "ratchet", "fall"),
			switchKnob("repeats", "Repeats", 3, "1", "2", "4", "8", "20", "50"),
			percentKnob("gate", "Gate", 10, 75),
			percentKnob("fade", "Fade", 0, 3),
			percentKnob("mix", "Mix", 0, 100),
		}})
}

var repeats = [6]int{1, 2, 4, 8, 20, 50}

// stutter lets a slice of the sound through and then plays it again a number of
// times in place of what comes in, over and over. Each stroke starts a slice of its own
// at once, so that every note is heard before it is fired: its pick from what is recent,
// and what follows live. In quick playing soft notes count too. In a rest nothing is fired.
type stutter struct {
	line     *signal.Delay
	recent   *signal.Line // a stroke waits here until it is noticed
	strokes  strokes
	onsets   int
	slice    int  // frames that the line has of the slice
	at       int  // frames into the slice or into its repeat
	round    int  // 0 while the slice is taken
	late     bool // whether it begins with what is recent
	rests    bool
	pause    int // frames since the last stroke
	length   int
	long     int // from one start of a repeat to the next
	open     int // how much of that is heard
	speed    float32
	swells   bool // as a sound that is turned around does
	level    float32
	loud     float32 // the most of this slice
	top      float32 // the most of late
	last     float32
	step     float32 // what a stroke cuts off dies away
	since    int     // frames since then
	dry, wet signal.Smooth
}

const (
	edge   = Rate / 400      // frames that a slice fades in and out over
	recent = 8 * Rate / 1000 // frames in which a stroke is noticed
	pick   = Rate / 100      // frames until what began late is live, and as many to get there
	brisk  = 6 * Rate / 10   // frames between two strokes of quick playing
)

func newStutter() Block {
	return &stutter{line: newLine(1), recent: signal.NewLine(recent), strokes: newStrokes(), since: edge,
		dry: signal.Smooth{Value: 0.5}, wet: signal.Smooth{Value: 0.5}}
}

func (s *stutter) Process(samples, knobs []float32, context *Context) {
	length, last := int(noteTime(knobs[0], knobs[1], context)), repeats[choice(knobs[3], len(repeats))]
	mix := knobs[6] / 100
	dry, wet := s.levels(mix)
	for i, in := range samples {
		s.strokes.next(in)
		struck := s.onsets != s.strokes.onsets
		s.onsets = s.strokes.onsets
		if s.pause++; struck {
			s.strokes.keen, s.pause = s.pause < brisk, 0
		} else if s.pause > brisk {
			s.strokes.keen = false
		}
		switch {
		case struck && s.round == 0 && (s.rests || s.at < s.open-edge):
			// it is heard already, so only the slice starts again
			if s.late = s.late && s.at < pick; s.late {
				s.at = min(s.at, edge)
			} else {
				s.at = min(s.at, recent)
			}
			s.rests = false
		case struck:
			// nothing may come late beside the dry sound
			s.at, s.round, s.rests, s.late = 0, 0, false, mix == 1
			s.start(length, knobs)
			dry, wet = s.levels(mix)
		case s.at >= s.length:
			s.rests = s.round == 0 && s.loud <= max(0.03*s.top, 0.001)
			if s.round++; s.rests || s.round > last || s.level < 0.1 {
				s.round = 0
			}
			s.at, s.late = 0, false
			s.start(length, knobs)
			dry, wet = s.levels(mix)
		}
		output := in
		if old := s.recent.Process(in); s.late {
			output = blend(old, in, curve(min(float32(max(s.at-pick, 0))/pick, 1)))
		}
		if s.round == 0 {
			s.line.Write(output)
			s.slice = s.at + 1
			s.loud = max(s.loud, in, -in)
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
		if !s.rests {
			output *= s.level * curve(min(float32(max(min(n, s.open-n, s.length-s.at), 0))/edge, 1))
		}
		if struck {
			s.step, s.since = s.last-output, 0
		}
		if s.since < edge {
			output += s.step * curve(1-float32(s.since)/edge)
			s.since++
		}
		s.last = output
		s.at++
		samples[i] = overlapping(s.dry.Next(dry)*in, s.wet.Next(wet)*output)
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
	if s.round == 0 {
		s.top = max(s.top*signal.Exp2(-0.25*float32(s.length)/Rate), s.loud)
		s.loud = 0
	}
	gate := knobs[4] / 100
	if s.round == 0 {
		gate = max(gate, 0.5) // so that no note is lost
	}
	s.long, s.speed, s.swells = s.length, 1, false
	s.level = float32(math.Pow(1-0.8*float64(knobs[5]/100), float64(s.round)))
	if s.round > 0 {
		s.level *= 1.25 * signal.Exp2(-0.25*signal.Log2(gate/0.75)) // it is cut short
		switch choice(knobs[2], 4) {
		case 1:
			s.speed, s.swells = -1, true
		case 2: // each repeat splits in two, then four, then eight
			s.long = max(s.length>>min(s.round, 3), Rate/40)
		case 3: // each is a fourth lower
			s.speed = float32(math.Pow(0.75, float64(s.round)))
		}
	}
	s.open = max(int(gate*float32(s.long)), 2*edge)
}
