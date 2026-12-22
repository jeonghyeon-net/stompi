package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	p := echoKnobs(420, 60, 65, cutKnobs(150, 6000,
		switchKnob("pitch", "Pitch", 0, "octave up", "fifth up", "octave and fifth", "octave down", "up and down"),
		switchKnob("direction", "Direction", 0, "reverse", "forward"),
		Param{Name: "grain", Title: "Grain", Unit: "ms", Min: 40, Max: 600, Default: 240, Log: true},
	)...)
	p[5].Max = 10000 // what is above would fold back when it goes up an octave
	register(&Kind{Name: "crystals", Title: "Crystal Echoes", Group: "delay",
		About: "Repeats that climb an octave or a fifth, note by note",
		New:   func() Block { return wide(newCrystals()) }, Params: p})
}

// intervals are the pitch of the left and the right voice.
var intervals = [5][2]float32{{2, 2}, {1.5, 1.5}, {2, 1.5}, {0.5, 0.5}, {2, 0.5}}

// crystals cuts its repeats into grains and plays each at another pitch,
// backwards too; since they are fed back, every repeat climbs on.
type crystals struct {
	echo
	cuts
	steep  signal.StateVariable
	line   *signal.Delay
	grains [4]grain // two for each side, half a grain apart
	next   int      // frames until the next one starts
	turn   int
}

// grain is a stretch of the line that a head plays at its own speed.
type grain struct {
	ago, speed  float32 // frames back, and what it adds to them each frame
	phase, step float32
}

func (g *grain) read(line *signal.Delay) float32 {
	if g.phase >= 1 {
		return 0
	}
	y := ago(line, g.ago) * curve(min(2*g.phase, 2-2*g.phase))
	g.ago += g.speed
	g.phase += g.step
	return y
}

func newCrystals() *crystals {
	return &crystals{line: newLine(2)}
}

func (k *crystals) ProcessStereo(l, r, p []float32, c *Context) {
	if k.asleep(l, r, p, c) {
		return
	}
	k.tune(p[4], p[5])
	k.steep.Tune(min(1.2*k.most.hz, 10000), 0.6)
	for i := range l {
		if k.next--; k.next <= 0 {
			k.start(p)
		}
		left := k.grains[0].read(k.line) + k.grains[2].read(k.line)
		right := k.grains[1].read(k.line) + k.grains[3].read(k.line)
		s := k.cut(0.5*(l[i]+r[i]) + k.back()*0.5*(left+right))
		s, _, _ = k.steep.Process(s)
		k.line.Write(signal.Bound(s))
		l[i], r[i] = k.mix2(l[i], r[i], left, right)
	}
	k.update(len(l))
}

// start starts the next grain: left and right take turns, so that a side
// always fades in while the other is loudest.
func (k *crystals) start(p []float32) {
	if k.grains[k.turn].phase < 1 && k.grains[k.turn].step > 0 {
		k.next = 1 // it still plays, as grains just became shorter
		return
	}
	length := p[8] * Rate / 1000
	k.next = int(length / 4)
	pitch := intervals[choice(p[6], len(intervals))][k.turn&1]
	g := grain{ago: k.time, speed: 1 + pitch, step: 1 / (4 * float32(k.next))}
	if choice(p[7], 2) == 1 {
		g.speed = 1 - pitch
		g.ago += max(-g.speed, 0) * length
	}
	k.grains[k.turn] = g
	k.turn = (k.turn + 1) % len(k.grains)
}
