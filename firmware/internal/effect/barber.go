package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "barber", Title: "Endless Phaser", Group: "modulation",
		About: "A phaser that rises or falls forever",
		New:   func() Block { return wide(newBarber()) },
		Parameters: []Parameter{
			sweepRate(0.02, 5, 0.45),
			sweepSync,
			switchKnob("direction", "Direction", 0, "up", "down", "apart"),
			percentKnob("depth", "Depth", 0, 100),
			percentKnob("resonance", "Resonance", 0, 70),
			{Name: "width", Title: "Width", Unit: "octaves", Min: 1, Max: 9, Default: 5, Log: true},
			spreadKnob(10),
		}})
}

// barber moves its notches up without end, or down, like the stripes of a barber's
// pole: a chain of allpass filters spread over the spectrum, whose sound is turned by a
// phase that only ever grows, as Harald Bode's barber pole phaser does. What is fed back
// is turned again, so that the peaks between the notches climb too. The chain is as wide
// as the knob says. Apart, the notches part from the middle on the left and meet there
// on the right.
type barber struct {
	oscillator oscillator
	knobs      eased
	sides      [2]struct {
		chain     [8]signal.Allpass
		gains     [8]float32
		hilbert   signal.Hilbert
		middle    signal.OnePole
		cosine    slide
		low, high slide    // the sine of what is below and above the middle
		way       [2]slide // where these two go: 1 is up, -1 is down
		mix       mixer
		tuned     [2]float32 // the middle and the width that the gains are for
		past      [8]float32 // to feed back, a little late, which is quicker
		at        int
	}
}

func newBarber() *barber {
	barber := &barber{oscillator: newOscillator(0.45)}
	for s := range barber.sides {
		barber.sides[s].middle.Tune(700)
	}
	return barber
}

func (b *barber) ProcessStereo(left, right, knobs []float32, context *Context) {
	frequency := sweepTarget(knobs[0], knobs[1], context)
	ways := [3][2][2]float32{{{1, 1}, {1, 1}}, {{-1, -1}, {-1, -1}}, {{-1, 1}, {1, -1}}}[choice(knobs[2], 3)]
	for len(left) > 0 {
		count := min(len(left), span)
		phase, smoothed := b.oscillator.span(frequency, count), b.knobs.span(knobs)
		depth, resonance := smoothed[3]/100, 0.88*smoothed[4]/100
		level := 1.15 / float32(math.Sqrt(float64(1+depth*depth/(1-0.75*resonance*resonance))))
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &b.sides[s]
			turn, center := phase+float32(s)*smoothed[6]/200, 700*signal.Exp2((float32(s)-0.5)*smoothed[6]/50)
			if at := [2]float32{center, smoothed[5]}; at != side.tuned {
				side.tuned = at
				for i := range side.gains {
					side.gains[i] = signal.AllpassGain(min(center*signal.Exp2(smoothed[5]*(float32(i)-3.5)/8), 20000))
				}
			}
			side.cosine.to(signal.Sine(turn+0.25), count)
			for i, slide := range []*slide{&side.low, &side.high} {
				side.way[i].now += 0.03 * (ways[s][i] - side.way[i].now)
				slide.to(side.way[i].now*signal.Sine(turn), count)
			}
			side.mix.to(level, level*depth, count)
			chain, gains := &side.chain, &side.gains
			for i, value := range samples {
				side.at = (side.at + 1) % len(side.past)
				output := value + resonance*signal.Tanh(side.past[side.at])
				for j := range chain {
					output = chain[j].Process(output, gains[j])
				}
				cosine, sine := side.hilbert.Process(output)
				low, high := side.middle.Process(sine)
				output = cosine*side.cosine.next() - low*side.low.next() - high*side.high.next()
				side.past[side.at] = output
				samples[i] = side.mix.next(value, output)
			}
		}
		left, right = left[count:], right[count:]
	}
}
