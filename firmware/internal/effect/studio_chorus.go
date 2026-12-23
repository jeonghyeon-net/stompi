package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "studio-chorus", Title: "Studio Chorus", Group: "modulation",
		About: "Three voices like polished glass around your guitar",
		New:   func() Block { return wide(newStudioChorus()) },
		Parameters: []Parameter{
			sweepRate(0.05, 5, 0.45),
			sweepSync,
			percentKnob("depth", "Depth", 0, 60),
			percentKnob("center", "Center", 0, 45),
			percentKnob("sides", "Sides", 0, 65),
			percentKnob("gloss", "Gloss", 0, 75),
			percentKnob("dry", "Dry", 0, 15),
		}})
}

// studioChorus is the chorus of the racks of the eighties: three delays, on the
// left, in the middle and on the right, each with a sweep of its own that never
// meets the others in the same place, around a guitar that stays in the middle. Gloss
// lifts the highs of the voices.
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
	chorus := &studioChorus{oscillator: newOscillator(0.45)}
	for s := range chorus.line {
		chorus.line[s] = signal.NewDelay(Rate / 25)
		chorus.split[s].Tune(190, 0.5)
	}
	for v := range chorus.voices {
		chorus.voices[v].slow.Phase = float32(v) / 3
		chorus.voices[v].low.Tune(3000)
	}
	return chorus
}

// studioTimes are the delays of the voices in ms, and how fast each one's own
// sweep is against the common one.
var studioTimes, studioRates = [3]float32{9.5, 13, 11}, [3]float32{1, 0.73, 1.21}

func (c *studioChorus) ProcessStereo(left, right, knobs []float32, context *Context) {
	frequency := sweepTarget(knobs[0], knobs[1], context)
	for len(left) > 0 {
		count := min(len(left), span)
		phase, smoothed := c.oscillator.span(frequency, count), c.knobs.span(knobs)
		rate := c.oscillator.frequency.Value
		// at most some 60 cents each way, however fast
		swing := smoothed[2] / 100 * min(0.0085, 0.009/rate) * Rate
		for v := range c.voices {
			voice := &c.voices[v]
			own := voice.slow.Next(studioRates[v] * rate * float32(count))
			voice.at.to(studioTimes[v]*Rate/1000+swing*(0.6*signal.Sine(own)+0.4*signal.Sine(phase+float32(v)/3)), count)
			level := 1.4 * smoothed[4] / 100
			if v == 1 {
				level = 5.5 * smoothed[3] / 100
			}
			// far to one side it is upside down on the other, and quiet where both are heard as one
			for s := range voice.gain {
				voice.gain[s].to(level*(0.3+(float32(s)-0.5)*1.4*float32(v-1)), count)
			}
		}
		c.dry.to(2.2*smoothed[6]/100, count)
		c.gloss.to(3.5*smoothed[5]/100, count)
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
