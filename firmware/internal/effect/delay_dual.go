package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	right := sweepSync
	right.Name, right.Title = "sync-right", "Sync right"
	p := echoKnobs(375, 60, 50, cutKnobs(80, 8000,
		Param{Name: "right", Title: "Time right", Unit: "ms", Min: 20, Max: 2000, Default: 560, Log: true},
		right,
		percentKnob("cross", "Cross feedback", 0, 30),
	)...)
	p[0].Title, p[1].Title = "Time left", "Sync left"
	register(&Kind{Name: "dual", Title: "Dual Delay", Group: "delay",
		About: "Two delays, one for each side",
		New:   func() Block { return wide(newDual()) }, Params: p})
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

func (d *dual) ProcessStereo(l, r, p []float32, c *Context) {
	if d.asleep(l, r, p, c) {
		return
	}
	d.heads[0].aim(d.time)
	d.heads[1].aim(noteTime(p[6], p[7], c))
	d.cuts[0].tune(p[4], p[5])
	d.cuts[1].tune(p[4], p[5])
	cross := p[8] / 100
	for i := range l {
		left, right := d.heads[0].read(d.lines[0]), d.heads[1].read(d.lines[1])
		back, turn := d.back(), d.cross.Next(cross)*(right-left)
		d.lines[0].Write(signal.Bound(d.cuts[0].cut(l[i] + back*(left+turn))))
		d.lines[1].Write(signal.Bound(d.cuts[1].cut(r[i] + back*(right-turn))))
		l[i], r[i] = d.mix2(l[i], r[i], left, right)
	}
	d.update(len(l))
}
