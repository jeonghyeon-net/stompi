package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "ping-pong", Title: "Ping-Pong Delay", Group: "delay",
		About:  "Repeats that jump from side to side",
		New:    func() Block { return wide(newPingpong()) },
		Params: echoKnobs(260, 70, 60, cutKnobs(100, 6000, percentKnob("width", "Width", 0, 100))...)})
}

// pingpong repeats on the left and then on the right. Width is how far the
// right falls behind the left: from together, in the middle, by way of a
// gallop, to an even bounce.
type pingpong struct {
	echo
	cuts
	line              *signal.Delay
	left, right, last head
	far               signal.Smooth
}

func newPingpong() *pingpong {
	return &pingpong{line: newLine(2)}
}

func (b *pingpong) ProcessStereo(l, r, p []float32, c *Context) {
	if b.asleep(l, r, p, c) {
		return
	}
	b.tune(p[4], p[5])
	width := p[6] / 100
	b.left.aim(b.time)
	b.right.aim(b.time * (1 + width))
	b.last.aim(b.time * 2)
	for i := range l {
		back := b.back()
		left := b.left.read(b.line)
		right := b.right.read(b.line) * (1 + b.far.Next(width)*(back-1))
		b.line.Write(signal.Bound(b.cut(0.5*(l[i]+r[i]) + back*back*b.last.read(b.line))))
		l[i], r[i] = b.mix2(l[i], r[i], left, right)
	}
	b.update(len(l))
}
