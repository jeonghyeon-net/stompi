package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "ping-pong", Title: "Ping-Pong Delay", Group: "delay",
		About:      "Repeats that bounce near and far, from side to side",
		New:        func() Block { return wide(newPingPong()) },
		Parameters: echoKnobs(230, 72, 56, cutKnobs(120, 9000, percentKnob("width", "Width", 0, 100))...)})
}

// pingPong repeats on the left and then on the right. Width is how far the
// right falls behind the left: from together, in the middle, by way of a
// gallop, to an even bounce. What is close is light and what is on
// the other side dull, so that one ear alone hears it go to and fro too, as a clock ticks.
type pingPong struct {
	echo
	cuts
	line              *signal.Delay
	left, right, last head
	far               signal.Smooth
	distant           [2]signal.StateVariable
	close             [2]signal.OnePole
}

func newPingPong() *pingPong {
	bounce := &pingPong{line: newLine(2)}
	for i := range bounce.distant {
		bounce.distant[i].Tune(900, 0.8)
		bounce.close[i].Tune(700)
	}
	return bounce
}

func (b *pingPong) ProcessStereo(left, right, knobs []float32, context *Context) {
	if b.asleep(left, right, knobs, context) {
		return
	}
	b.tune(knobs[4], knobs[5])
	width := knobs[6] / 100
	b.left.aim(b.time)
	b.right.aim(b.time * (1 + width))
	b.last.aim(b.time * 2)
	for i := range left {
		back, far := b.back(), b.far.Next(width)
		loud := 1 + 0.2*far // each side alone has to be louder
		wetLeft := loud * b.left.read(b.line)
		wetRight := loud * b.right.read(b.line) * (1 + far*(back-1))
		distantLeft, _, _ := b.distant[0].Process(wetLeft)
		distantRight, _, _ := b.distant[1].Process(wetRight)
		lowLeft, _ := b.close[0].Process(wetLeft)
		lowRight, _ := b.close[1].Process(wetRight)
		wetLeft += far * (distantRight - 0.75*lowLeft)
		wetRight += far * (distantLeft - 0.75*lowRight)
		b.line.Write(signal.Bound(b.cut(0.5*(left[i]+right[i]) + back*back*b.last.read(b.line))))
		left[i], right[i] = b.mixStereo(left[i], right[i], wetLeft, wetRight)
	}
	b.update(len(left))
}
