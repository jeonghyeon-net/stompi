package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	right := sweepSync
	right.Name, right.Title = "sync-right", "Sync right"
	parameters := echoKnobs(375, 60, 50, cutKnobs(80, 8000,
		Parameter{Name: "right", Title: "Time right", Unit: "ms", Min: 20, Max: 2000, Default: 560, Log: true},
		right,
		percentKnob("cross", "Cross feedback", 0, 30),
	)...)
	parameters[0].Title, parameters[1].Title = "Time left", "Sync left"
	register(&Kind{Name: "dual", Title: "Dual Delay", Group: "delay",
		About: "Two delays, one for each side",
		New:   func() Block { return wide(newDual()) }, Parameters: parameters})
}

// dual is a delay for each side, with a time of its own. Cross is how much of
// the repeats of each goes on to the other side.
type dual struct {
	echo
	cuts  [2]cuts
	lines [2]*signal.Delay
	heads [2]head
	cross signal.Smooth
}

func newDual() *dual {
	return &dual{lines: [2]*signal.Delay{newLine(1), newLine(1)}}
}

func (d *dual) ProcessStereo(left, right, knobs []float32, context *Context) {
	if d.asleep(left, right, knobs, context) {
		return
	}
	d.heads[0].aim(d.time)
	d.heads[1].aim(noteTime(knobs[6], knobs[7], context))
	d.cuts[0].tune(knobs[4], knobs[5])
	d.cuts[1].tune(knobs[4], knobs[5])
	cross := knobs[8] / 100
	for i := range left {
		wetLeft, wetRight := d.heads[0].read(d.lines[0]), d.heads[1].read(d.lines[1])
		back, turn := d.back(), d.cross.Next(cross)*(wetRight-wetLeft)
		d.lines[0].Write(signal.Bound(d.cuts[0].cut(left[i] + back*(wetLeft+turn))))
		d.lines[1].Write(signal.Bound(d.cuts[1].cut(right[i] + back*(wetRight-turn))))
		left[i], right[i] = d.mixStereo(left[i], right[i], wetLeft, wetRight)
	}
	d.update(len(left))
}
