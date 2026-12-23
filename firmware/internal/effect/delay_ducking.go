package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "ducking", Title: "Ducking Delay", Group: "delay",
		About: "Waits while you play, then floods the gap with repeats",
		New:   newDucking, Parameters: echoKnobs(310, 80, 60, cutKnobs(80, 7000,
			percentKnob("duck", "Duck", 0, 58),
			Parameter{Name: "threshold", Title: "Threshold", Unit: "dB", Min: -17, Default: -4},
			Parameter{Name: "release", Title: "Release", Unit: "ms", Min: 50, Max: 6000, Default: 80, Log: true},
		)...)})
}

// ducking keeps its repeats down at each stroke, and lets them rise over the strings as
// those die away, or in a gap: only what is near the loudest of late counts as playing.
// At first they stay some 15 dB down under a stroke, and come back louder than any other
// delay; all the way up nothing is left while someone plays.
type ducking struct {
	echo
	cuts  [2]cuts
	lines [2]*signal.Delay
	head  [2]head
	level signal.Envelope
	top   float32 // octaves of level, of the loudest of late
	down  float32 // from 0 to 1
	duck  signal.Smooth
}

func newDucking() Block {
	ducking := &ducking{lines: [2]*signal.Delay{newLine(1), newLine(1)}, top: -20}
	ducking.allowed = 0.8
	ducking.level.Times(0.015, 0.06) // so that the click of the pick does not count
	return ducking
}

func (d *ducking) Process(samples, knobs []float32, context *Context) {
	d.play([][]float32{samples}, knobs, context)
}

func (d *ducking) ProcessStereo(left, right, knobs []float32, context *Context) {
	d.play([][]float32{left, right}, knobs, context)
}

func (d *ducking) play(sides [][]float32, knobs []float32, context *Context) {
	left, right := sides[0], sides[len(sides)-1]
	if d.asleep(left, right, knobs, context) {
		return
	}
	for s := range sides {
		d.head[s].aim(d.time)
		d.cuts[s].tune(knobs[4], knobs[5])
	}
	part := knobs[6] / 100
	depth, least := part*(2-part), knobs[7]-7*part*part*part // what ducks more also hears softer notes
	fall := float32(len(left)) / Rate / 4                    // 1.5 dB a second
	if !context.Off {
		d.top -= fall
	}
	attack, release := float32(1.0/(0.005*Rate)), 1000/(knobs[8]*Rate)
	for i := range left {
		if !context.Off {
			level := signal.Log2(d.level.Next(max(left[i], -left[i], right[i], -right[i])) + 1e-6)
			d.top = max(d.top, level)
			// the threshold counts from the loudest of late, so that a soft guitar ducks as
			// much; noise does not
			over := min(max(min(6.02*(level-d.top)-least, 6.02*level+60)/3, 0), 1)
			if over > d.down {
				d.down += attack * (over - d.down)
			} else {
				d.down += release * (over - d.down)
			}
		}
		deep, back := d.duck.Next(depth), d.back()
		duck := (1 + 1.2*deep*(1-d.down)) * (1 - deep*d.down)
		var wet [2]float32
		for s, samples := range sides {
			y := d.head[s].read(d.lines[s])
			d.lines[s].Write(signal.Bound(d.cuts[s].cut(samples[i] + back*y)))
			wet[s] = duck * y
		}
		if len(sides) == 1 {
			left[i] = d.mix(left[i], wet[0])
		} else {
			left[i], right[i] = d.mixStereo(left[i], right[i], wet[0], wet[1])
		}
	}
	d.update(len(left))
}
