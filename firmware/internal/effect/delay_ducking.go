package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "ducking", Title: "Ducking Delay", Group: "delay",
		About: "Waits while you play, then floods the gap with repeats",
		New:   newDucking, Parameters: echoKnobs(310, 80, 60, cutKnobs(80, 7000,
			percentKnob("duck", "Duck", 0, 90),
			Parameter{Name: "threshold", Title: "Threshold", Unit: "dB", Min: -48, Max: -12, Default: -36},
			Parameter{Name: "release", Title: "Release", Unit: "ms", Min: 20, Max: 4000, Default: 150, Log: true},
		)...)})
}

// ducking keeps its repeats down at each stroke, and lets them rise over the strings as
// those die away, or in a gap: only what is near the loudest of late counts as playing.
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

// duckingLevel makes up for the repeats, which are as loud as the guitar in a gap.
const duckingLevel = 0.95

func newDucking() Block {
	ducking := &ducking{lines: [2]*signal.Delay{newLine(1), newLine(1)}, top: -20}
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
	// the repeats are down while someone plays, so the dry sound has to stay as loud
	d.wetTo, d.dryTo = balance(knobs[3])
	for s := range sides {
		d.head[s].aim(d.time)
		d.cuts[s].tune(knobs[4], knobs[5])
	}
	depth := knobs[6] / 100
	fall := float32(len(left)) / Rate / 4 // 1.5 dB a second
	d.top -= fall
	attack, release := float32(1.0/(0.005*Rate)), 1000/(knobs[8]*Rate)
	for i := range left {
		level := signal.Log2(d.level.Next(max(left[i], -left[i], right[i], -right[i])) + 1e-6)
		d.top = max(d.top, level)
		// all the way down 18 dB above the threshold and within some decibels of the loudest, more for a
		// deeper duck
		over := min(max(min((6.02*level-knobs[7])/18, (6.02*(level-d.top)+6+5*depth)/4), 0), 1)
		if over > d.down {
			d.down += attack * (over - d.down)
		} else {
			d.down += release * (over - d.down)
		}
		duck, back := 1-d.duck.Next(depth)*d.down, d.back()
		dry, wet := d.dry.Next(d.dryTo), 1.3*d.wet.Next(d.wetTo)
		for s, samples := range sides {
			y := d.head[s].read(d.lines[s])
			d.lines[s].Write(signal.Bound(d.cuts[s].cut(samples[i] + back*y)))
			d.loud = max(d.loud, y, -y)
			samples[i] = duckingLevel * (dry*samples[i] + wet*overlapping(duck*y))
		}
	}
	d.update(len(left))
}
