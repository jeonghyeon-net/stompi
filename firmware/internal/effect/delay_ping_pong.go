package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "ping-pong", Title: "Ping-Pong Delay", Group: "delay",
		About:      "Repeats that jump from side to side",
		New:        func() Block { return wide(newPingPong()) },
		Parameters: echoKnobs(260, 70, 60, cutKnobs(100, 6000, percentKnob("width", "Width", 0, 100))...)})
}

// pingpong repeats on the left and then on the right. Width is how far the
// right falls behind the left: from together, in the middle, by way of a
// gallop, to an even bounce.
type pingPong struct {
	echo
	cuts
	line              *signal.Delay
	left, right, last head
	far               signal.Smooth
}

func newPingPong() *pingPong {
	return &pingPong{line: newLine(2)}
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
		back := b.back()
		wetLeft := b.left.read(b.line)
		wetRight := b.right.read(b.line) * (1 + b.far.Next(width)*(back-1))
		b.line.Write(signal.Bound(b.cut(0.5*(left[i]+right[i]) + back*back*b.last.read(b.line))))
		left[i], right[i] = b.mixStereo(left[i], right[i], wetLeft, wetRight)
	}
	b.update(len(left))
}
