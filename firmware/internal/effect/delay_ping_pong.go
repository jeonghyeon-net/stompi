package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "ping-pong", Title: "Ping-Pong Delay", Group: "delay",
		About:      "Repeats that bounce near and far, from side to side",
		New:        func() Block { return wide(newPingPong()) },
		Parameters: echoKnobs(230, 72, 56, cutKnobs(120, guitarHigh, percentKnob("width", "Width", 0, 100))...)})
}

// pingPong repeats on the left and then on the right. Width is how far apart they are:
// from an even row in the middle to a bounce from wall to wall. What is close is light and
// what is on the other side dull, so that one ear alone hears it go to and fro too, as a
// clock ticks.
type pingPong struct {
	echo
	cuts
	line          *signal.Delay
	first, second head
	far           signal.Smooth
	dull          [2]signal.OnePole
}

func newPingPong() *pingPong {
	bounce := &pingPong{line: newLine(2)}
	bounce.allowed = 0.9
	for i := range bounce.dull {
		bounce.dull[i].Tune(500)
	}
	return bounce
}

func (b *pingPong) ProcessStereo(left, right, knobs []float32, context *Context) {
	if b.asleep(left, right, knobs, context) {
		return
	}
	b.tune(knobs[4], knobs[5])
	width := knobs[6] / 100
	b.first.aim(b.time)
	b.second.aim(b.time * 2)
	for i := range left {
		back, far := b.back(), b.far.Next(width)
		first, last := b.first.read(b.line), b.second.read(b.line)
		second := back * last
		b.line.Write(signal.Bound(b.cut(0.5*(left[i]+right[i]) + back*second)))
		lowFirst, _ := b.dull[0].Process(first)
		lowSecond, _ := b.dull[1].Process(second)
		loud, near := 0.9+0.3*far, 1-far // each side alone has to be louder
		wetLeft := loud * (first + near*second + far*(1.5*lowSecond-lowFirst))
		wetRight := loud * (second + near*first + far*(1.1*lowFirst-lowSecond))
		left[i], right[i] = b.mixStereo(left[i], right[i], wetLeft, wetRight)
	}
	b.update(len(left))
}
