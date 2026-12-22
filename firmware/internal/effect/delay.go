package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "delay", Title: "Digital Delay", Group: "delay",
		About:  "Clear repeats, just as you played",
		New:    newDelay,
		Params: echoKnobs(400, 45, 45, cutKnobs(20, 20000)...)})
}

// delay repeats the sound as it was. A new time comes in by a crossfade, so
// the pitch stays.
type delay struct {
	echo
	cuts
	line *signal.Delay
	head head
}

func newDelay() Block {
	return &delay{line: newLine(1)}
}

func (d *delay) Process(x, p []float32, c *Context) {
	if d.asleep(x, x, p, c) {
		return
	}
	d.tune(p[4], p[5])
	d.head.aim(d.time)
	for i, in := range x {
		y := d.head.read(d.line)
		d.line.Write(signal.Bound(d.cut(in + d.back()*y)))
		x[i] = d.mix(in, y)
	}
	d.update(len(x))
}
