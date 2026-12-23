package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "dimension", Title: "Wide Chorus", Group: "modulation",
		About: "A crowd of players at once: thick and wide, each a little late and out of tune",
		New:   func() Block { return wide(newDimension()) },
		Parameters: []Parameter{
			switchKnob("mode", "Mode", 1, "1", "2", "3", "4"),
			toneKnob(12000),
			cleanKnob(60),
			spreadKnob(60),
			percentKnob("mix", "Mix", 0, 70),
		}})
}

// dimensions are what the four buttons do: the rate, the delays of the nearest and of the
// farthest player in ms, how many cents the outer and the inner ones are off, how much
// they hear of each other, and how loud they are.
var dimensions = [4][7]float32{
	{0.7, 2, 4.5, 8, 5, 0.6, 0.58}, {1.15, 2.8, 8.8, 12, 8, 0.79, 0.54}, {0.5, 4.5, 18, 14, 9, 0.55, 0.6}, {1.8, 3.4, 8, 36, 30, 0.75, 0.48},
}

// stands are where the players stand, from the nearest to the farthest.
var stands = [4]float32{0, 1, 0.08, 0.54}

// dimension is a crowd of players without a sweep that one can hear: a triangle holds each of
// four voices sharp and then flat by as much, and at any time as many are sharp as flat, so
// that the sound beats as many players do, but never bends. All hear each other, so that four
// become sixteen and more: the matrix between them keeps the power. They stand close, or
// they would lag behind the hand and ring on as a room does. Two stand on each side. The
// farther they spread, the longer it takes them all to come, and the less each side has of
// the other's. What is below the clean lows stays as it is.
type dimension struct {
	oscillator oscillator
	knobs      eased
	mode       eased
	spread     creep
	swings     [2]creep // in frames
	crowd      slide
	even       *steadier
	players    [4]struct {
		line  *signal.Delay
		place creep
		at    float32
		voice [span]float32
	}
	sides [2]struct {
		split, low, air signal.OnePole
		mix             mixer
	}
}

func newDimension() *dimension {
	dimension := &dimension{oscillator: newOscillator(1.15), even: newSteadier(0, 1.4)}
	for i := range dimension.players {
		dimension.players[i].line = signal.NewDelay(Rate / 20)
	}
	for s := range dimension.sides {
		dimension.sides[s].air.Tune(2500)
	}
	return dimension
}

func (d *dimension) ProcessStereo(left, right, knobs []float32, _ *Context) {
	for len(left) > 0 {
		count := min(len(left), span)
		in := power(left[:count], right[:count])
		smoothed, mode := d.knobs.span(knobs), d.mode.span(dimensions[choice(knobs[0], 4)][:])
		phase := d.oscillator.span(mode[0], count)
		spread := d.spread.span(1+knobs[3]/100) - 1
		var swings [2]float32
		for i := range swings {
			swings[i] = d.swings[i].span((signal.Exp2(mode[3+i]/1200) - 1) * Rate / (4 * mode[0]))
		}
		for i := range d.players {
			player := &d.players[i]
			place := player.place.span(blend(mode[1], mode[2], stands[i]*(0.4+spread)) * Rate / 1000)
			turn := swings[i/2] * signal.Triangle(phase+0.27*float32(i/2))
			if i%2 == 1 {
				turn = -turn
			}
			from := player.at
			player.at = place + turn
			if from == 0 {
				from = player.at
			}
			voice := player.voice[:count]
			player.line.Glide(voice, from, player.at)
		}
		dry, wet := equal(smoothed[4] / 100)
		level := 1 - 0.2*smoothed[4]/100 // the lows of the players add up
		for s := range d.sides {
			side := &d.sides[s]
			side.split.Tune(smoothed[2])
			side.low.Tune(smoothed[1])
			side.mix.to(level*dry, level*mode[6]*wet, count)
		}
		d.crowd.to(0.5*mode[5], count)
		other := 1 - 0.006*smoothed[3]
		first, second, third, fourth := &d.players[0].voice, &d.players[1].voice, &d.players[2].voice, &d.players[3].voice
		for i := range left[:count] {
			var high [2]float32
			left[i], high[0] = d.sides[0].split.Process(left[i])
			right[i], high[1] = d.sides[1].split.Process(right[i])
			ours, theirs := first[i]+fourth[i], second[i]-third[i] // or the lows of all would add up
			for s, sample := range [2]*float32{&left[i], &right[i]} {
				side := &d.sides[s]
				heard, _ := side.low.Process([2]float32{ours + other*theirs, theirs + other*ours}[s])
				_, air := side.air.Process(heard)
				*sample += side.mix.next(high[s], heard+0.67*air)
			}
			a, b, part := first[i]+second[i], first[i]-second[i], d.crowd.next()
			c, e := third[i]+fourth[i], third[i]-fourth[i]
			first[i], second[i] = high[0]+part*(a+c), high[1]+part*(b+e)
			third[i], fourth[i] = high[1]+part*(a-c), high[0]+part*(b-e)
		}
		for i := range d.players {
			d.players[i].line.Put(d.players[i].voice[:count])
		}
		d.even.play(in, left[:count], right[:count])
		left, right = left[count:], right[count:]
	}
}
