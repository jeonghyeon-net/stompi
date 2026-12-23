package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "studio-chorus", Title: "Studio Chorus", Group: "modulation",
		About: "Three glassy voices that drift around you, each on its own",
		New:   func() Block { return wide(newStudioChorus()) },
		Parameters: []Parameter{
			sweepRate(0.05, 5, 0.7),
			sweepSync,
			percentKnob("depth", "Depth", 0, 60),
			percentKnob("center", "Center", 0, 45),
			percentKnob("sides", "Sides", 0, 65),
			percentKnob("gloss", "Gloss", 0, 25),
			percentKnob("dry", "Dry", 0, 25),
		}})
}

// studioChorus is the chorus of the racks of the eighties: three delays, on the
// left, in the middle and on the right, each with a sweep of its own, on which it
// also drifts from one side to the other: in either output they come and go one
// after another. Gloss lifts the highs of the voices.
type studioChorus struct {
	oscillator oscillator
	knobs      eased
	line       [2]*signal.Delay
	voices     [3]struct {
		slow signal.Oscillator
		at   slide
		gain [2]slide
		low  signal.OnePole
	}
	split      [2]signal.StateVariable
	dry, gloss slide
}

func newStudioChorus() *studioChorus {
	chorus := &studioChorus{oscillator: newOscillator(0.7)}
	for s := range chorus.line {
		chorus.line[s] = signal.NewDelay(Rate / 20)
		chorus.split[s].Tune(90, 0.5)
	}
	for v := range chorus.voices {
		chorus.voices[v].slow.Phase = float32(v) / 3
		chorus.voices[v].low.Tune(3000)
	}
	return chorus
}

// studioTimes are the delays of the voices in ms, and how fast each one's own
// sweep is against the common one.
var studioTimes, studioRates = [3]float32{9, 17, 26}, [3]float32{1, 0.61, 1.37}

func (c *studioChorus) ProcessStereo(left, right, knobs []float32, context *Context) {
	frequency := sweepTarget(knobs[0], knobs[1], context)
	for len(left) > 0 {
		count := min(len(left), span)
		phase, smoothed := c.oscillator.span(frequency, count), c.knobs.span(knobs)
		rate, depth := c.oscillator.frequency.Value, smoothed[2]/100
		// at most some 60 cents each way, however fast
		swing := depth * min(0.0085, 0.009/rate) * Rate
		center, sides, dry := 2.2*smoothed[3]/100, 1.5*smoothed[4]/100, 0.01*smoothed[6]*(0.6+0.029*smoothed[6])
		gloss := 0.01 * smoothed[5] * (4 + 0.02*smoothed[5])
		// as loud whichever of them one hears
		level := 1.05 / float32(math.Sqrt(float64((0.3+center*center+sides*sides+dry*dry)*(1+0.12*gloss*gloss))))
		for v := range c.voices {
			voice := &c.voices[v]
			own := voice.slow.Next(studioRates[v] * rate * float32(count))
			voice.at.to(studioTimes[v]*Rate/1000+swing*(0.6*signal.Sine(own)+0.4*signal.Sine(phase+float32(v)/3)), count)
			loud := level * sides
			if v == 1 {
				loud = level * center
			}
			for s := range voice.gain {
				side := 2*float32(s) - 1
				drift := min(1.4*depth, 1) * signal.Sine(own+0.25) * side
				voice.gain[s].to(loud*(1+drift)*(1+side*0.5*float32(v-1)), count)
			}
		}
		c.dry.to(level*dry, count)
		c.gloss.to(gloss, count)
		output := right[:count]
		for i, a := range left[:count] {
			b := output[i]
			first, _, high := c.split[0].Process(a)
			a = -high
			c.line[0].Write(a)
			second, _, high := c.split[1].Process(b)
			b = -high
			c.line[1].Write(b)
			dry, gloss := c.dry.next(), c.gloss.next()
			// the lowest notes stay where they are
			a, b = first+dry*a, second+dry*b
			for v := range c.voices {
				voice := &c.voices[v]
				at := voice.at.next()
				var y float32
				switch v { // each hears its own side of a stereo sound
				case 0:
					y = c.line[0].Read(at)
				case 1:
					y = 0.5 * (c.line[0].Read(at) + c.line[1].Read(at))
				case 2:
					y = c.line[1].Read(at)
				}
				_, high := voice.low.Process(y)
				y += gloss * high
				a += voice.gain[0].next() * y
				b += voice.gain[1].next() * y
			}
			left[i], output[i] = 0.75*a, 0.75*b
		}
		left, right = left[count:], right[count:]
	}
}
