package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "delay", Title: "Digital Delay", Group: "delay",
		About:      "Pristine repeats, each as bright and as full as you played",
		New:        newDelay,
		Parameters: echoKnobs(450, 50, 58, cutKnobs(guitarLow, guitarHigh)...)})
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

func (d *delay) Process(samples, knobs []float32, context *Context) {
	if d.asleep(samples, samples, knobs, context) {
		return
	}
	d.tune(knobs[4], knobs[5])
	d.head.aim(d.time)
	for i, in := range samples {
		y := d.head.read(d.line)
		d.line.Write(signal.Bound(d.cut(in + d.back()*y)))
		samples[i] = d.mix(in, y)
	}
	d.update(len(samples))
}
