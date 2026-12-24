package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "reverse", Title: "Reverse Delay", Group: "delay",
		About:      "Phrases that rush back at you backwards",
		New:        newReverse,
		Parameters: echoKnobs(750, 30, 68, cutKnobs(guitarLow, guitarHigh, percentKnob("swell", "Swell", 0, 25))...)})
}

// reverse plays each stretch of the sound backwards once it is over. Two heads
// take turns; swell is how much of its stretch each fades over.
type reverse struct {
	echo
	cuts
	line  *signal.Delay
	heads [2]back
	turn  int
	left  int // frames until the other head starts
}

// back is a head that runs away from the present twice as fast as the tape.
type back struct{ at, length, fade int }

func (b *back) read(line *signal.Delay) float32 {
	if b.at >= b.length {
		return 0
	}
	edge := min(b.at, b.length-b.at)
	output := line.At(1 + 2*b.at)
	if edge < b.fade {
		output *= signal.Sine(0.25 * float32(edge) / float32(b.fade)) // as loud in the middle, for two unlike sounds
	}
	b.at++
	return output
}

func newReverse() Block {
	return &reverse{line: newLine(4)}
}

func (r *reverse) Process(samples, knobs []float32, context *Context) {
	if r.asleep(samples, samples, knobs, context) {
		return
	}
	r.tune(knobs[4], knobs[5])
	for i, in := range samples {
		if r.left == 0 {
			r.left = int(r.time)
			fade := max(int(r.time*knobs[6]/100), min(Rate/200, r.left/2))
			// the other head has to be silent when its turn comes again
			if last := &r.heads[r.turn]; last.length-last.at > r.left {
				last.length, last.fade = last.at+r.left, r.left
			}
			r.turn = 1 - r.turn
			r.heads[r.turn] = back{length: r.left + fade, fade: fade}
		}
		r.left--
		y := r.heads[0].read(r.line) + r.heads[1].read(r.line)
		r.line.Write(signal.Bound(r.cut(in + r.back()*y)))
		samples[i] = r.mix(in, y)
	}
	r.update(len(samples))
}
