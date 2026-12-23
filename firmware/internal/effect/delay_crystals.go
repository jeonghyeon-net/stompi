package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	parameters := echoKnobs(420, 60, 52, cutKnobs(150, 6000,
		switchKnob("pitch", "Pitch", 0, "octave up", "fifth up", "octave and fifth", "octave down", "up and down"),
		switchKnob("direction", "Direction", 0, "reverse", "forward"),
		Parameter{Name: "grain", Title: "Grain", Unit: "ms", Min: 40, Max: 600, Default: 240, Log: true},
	)...)
	parameters[5].Max, parameters[5].OffMost = 10000, false // what is above would fold back when it goes up an octave
	register(&Kind{Name: "crystals", Title: "Crystal Echoes", Group: "delay",
		About: "Repeats that climb an octave or a fifth each time",
		New:   func() Block { return wide(newCrystals()) }, Parameters: parameters})
}

// intervals are the pitch of the left and the right voice.
var intervals = [5][2]float32{{2, 2}, {1.5, 1.5}, {1.5, 2}, {0.5, 0.5}, {2, 0.5}}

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

func (k *crystals) ProcessStereo(left, right, knobs []float32, context *Context) {
	if k.asleep(left, right, knobs, context) {
		return
	}
	k.tune(knobs[4], knobs[5])
	k.steep.Tune(min(1.2*k.most.frequency, 10000), 0.6)
	for i := range left {
		if k.next--; k.next <= 0 {
			k.start(knobs)
		}
		wetLeft := k.grains[0].read(k.line) + k.grains[2].read(k.line)
		wetRight := k.grains[1].read(k.line) + k.grains[3].read(k.line)
		s := k.cut(0.5*(left[i]+right[i]) + k.back()*0.5*(wetLeft+wetRight))
		s, _, _ = k.steep.Process(s)
		k.line.Write(signal.Bound(s))
		// each side hears both voices, its own over the other
		left[i], right[i] = k.mixStereo(left[i], right[i], 0.85*wetLeft+0.55*wetRight, 0.85*wetRight+0.55*wetLeft)
	}
	k.update(len(left))
}

// start starts the next grain: left and right take turns, so that a side
// always fades in while the other is loudest.
func (k *crystals) start(knobs []float32) {
	if k.grains[k.turn].phase < 1 && k.grains[k.turn].step > 0 {
		k.next = 1 // it still plays, as grains just became shorter
		return
	}
	length := knobs[8] * Rate / 1000
	k.next = int(length / 4)
	pitch := intervals[choice(knobs[6], len(intervals))][k.turn&1]
	grain := grain{ago: k.time, speed: 1 + pitch, step: 1 / (4 * float32(k.next))}
	if choice(knobs[7], 2) == 1 {
		grain.speed = 1 - pitch
		grain.ago += max(-grain.speed, 0) * length
	}
	if before := &k.grains[(k.turn+2)%len(k.grains)]; before.phase < 1 && before.step > 0 {
		grain.ago += k.fit(grain, *before, length/4)
	}
	k.grains[k.turn] = grain
	k.turn = (k.turn + 1) % len(k.grains)
}

// fit returns how much further back a grain should start so that it sounds like
// the one before it when they are equally loud, some frames from now: else they
// cancel each other, and the sound shakes.
func (k *crystals) fit(grain, before grain, frames float32) (further float32) {
	const step, compared, reach = 8, 96, 84 // of 8 frames each: 16 ms, and 7 ms either way
	middle := int(grain.ago+grain.speed*frames) - step*compared/2
	other := int(before.ago+before.speed*frames) - step*compared/2
	// it may not start later than now, nor compare what is still to come
	least := max(-step*reach, 1-int(grain.ago), 1-middle)
	var sound [compared]float32
	for i := range sound {
		sound[compared-1-i] = k.line.At(other + i*step)
	}
	var past [compared + 2*reach + signal.Lags]float32
	for i := range past {
		past[len(past)-1-i] = k.line.At(middle + least + i*step)
	}
	var alike [2 * reach]float32
	likeness(alike[:], sound[:], past[:], 1)
	return float32(least + step*loudest(alike[:]))
}
