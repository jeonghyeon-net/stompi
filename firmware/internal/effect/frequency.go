package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "frequency", Title: "Frequency Shifter", Group: "modulation",
		About: "Clanging echoes that climb out of tune",
		New:   func() Block { return wide(newFrequency()) },
		Parameters: []Parameter{
			{Name: "shift", Title: "Shift", Unit: "Hz", Min: 0.1, Max: 1500, Default: 90, Log: true},
			switchKnob("direction", "Direction", 0, "up", "down", "apart"),
			percentKnob("feedback", "Feedback", 0, 65),
			{Name: "time", Title: "Time", Unit: "ms", Min: 1, Max: 500, Default: 170, Log: true},
			sweepSync,
			toneKnob(8000),
			percentKnob("mix", "Mix", 0, 50),
		}})
}

// frequency moves every partial by as many Hz, not by a ratio as a change of
// pitch does, so that they are in tune no more. Fed back through a delay each
// repeat goes further up or down, in a spiral; a shift of a few Hz makes an
// endless phaser, as what is heard of it is a few ms late: else all of it would
// swell and fade at once. Apart, the lows go down and the highs up on the left, and the
// other way round on the right.
type frequency struct {
	knobs eased
	delay float32 // in frames
	spin  signal.Spin
	sides [2]struct {
		line      *signal.Delay
		late      *signal.Delay // the wet sound
		at, after slide
		hilbert   signal.Hilbert
		middle    signal.OnePole
		way       [2]slide          // of the lows and the highs
		low       [2]signal.OnePole // of the dry sound, which is brighter, and the wet
		block     signal.OffsetBlocker
		mix       mixer
		feedback  slide
	}
}

// latest is the most frames that the wet sound is late.
const latest = Rate / 200

func newFrequency() *frequency {
	frequency := &frequency{}
	for s := range frequency.sides {
		frequency.sides[s].line = signal.NewDelay(Rate/2 + 4)
		frequency.sides[s].late = signal.NewDelay(latest + 4)
		frequency.sides[s].middle.Tune(500)
	}
	return frequency
}

func (f *frequency) ProcessStereo(left, right, knobs []float32, context *Context) {
	time := knobs[3] / 1000
	if s := Seconds(knobs[4], context); s > 0 {
		for time = s; time > 0.5; time /= 2 {
		}
	}
	ways := [3][2][2]float32{{{1, 1}, {1, 1}}, {{-1, -1}, {-1, -1}}, {{-1, 1}, {1, -1}}}[choice(knobs[1], 3)]
	for len(left) > 0 {
		count := min(len(left), span)
		smoothed := f.knobs.span(knobs)
		if f.delay == 0 {
			f.delay = time * Rate
		}
		// as a tape speeds up or slows down to a new time
		most := 0.5 * float32(count)
		f.delay += min(max(time*Rate-f.delay, -most), most)
		start := f.spin
		start.Tune(smoothed[0])
		feedback := 0.85 * smoothed[2] / 100
		dry, wet := equal(smoothed[6] / 100)
		wet *= float32(math.Sqrt(float64(1 - 0.6*feedback*feedback)))
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &f.sides[s]
			spin := start
			for i := range side.way {
				side.way[i].to(side.way[i].now+0.1*(ways[s][i]-side.way[i].now), count)
			}
			side.at.to(f.delay, count)
			side.after.to(min(f.delay, latest), count)
			side.low[0].Tune(3 * smoothed[5])
			side.low[1].Tune(smoothed[5])
			side.feedback.to(feedback, count)
			side.mix.to(dry, wet, count)
			for i, value := range samples {
				cosine, sine := side.hilbert.Process(value + side.feedback.next()*side.line.Read(side.at.next()))
				spin.Next()
				low, high := side.middle.Process(sine)
				y, _ := side.low[1].Process(cosine*spin.Cosine - (side.way[0].next()*low+side.way[1].next()*high)*spin.Sine)
				side.line.Write(signal.Tanh(side.block.Process(y)))
				side.late.Write(y)
				y = side.late.Read(side.after.next())
				dry, _ := side.low[0].Process(value)
				samples[i] = side.mix.next(dry, y)
			}
			f.spin = spin
		}
		left, right = left[count:], right[count:]
	}
}
