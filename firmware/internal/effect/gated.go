package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	registerSpace("gated-reverb", "Gated Reverb", "A wall of sound that breaks off all at once", 3.1, newGated,
		Parameter{Name: "hold", Title: "Gate", Unit: "ms", Min: 60, Max: 1000, Default: 420, Log: true},
		Parameter{Name: "release", Title: "Release", Unit: "ms", Min: 25, Max: 1500, Default: 25, Log: true},
		Parameter{Name: "threshold", Title: "Threshold", Unit: "dB", Min: -40, Max: -12, Default: -36},
		Parameter{Name: "shape", Title: "Fall to rise", Unit: "%", Min: -100, Max: 100},
		percentKnob("damping", "Damping", 0, 15),
		preDelayKnob(0), lowKnob(80), highKnob(12000, 12000), mixKnob(72))
}

// gated is the burst of the eighties: every attack opens a dense, bright wall
// of sound that stays up for a time and then is cut off.
type gated struct {
	first   *diffuser
	tank    *tank
	sparks  sparks
	player  player
	struck  float32 // seconds since the last stroke
	most    float32 // the loudest of it, as a gain
	ceiling float32
	open    float32 // seconds since the wall went up
	part    float32 // of the time that the wall stays up
	swell   bool    // no pick opened it, but a note that grew
	heard   float32 // seconds since there was nothing at all, as while it was off
	lately  float32 // how loud it was a moment ago, in dB
	before  float32 // and in the second before
	level   float32
	loud    float32 // the wall before it is squashed
	squash  float32
	slope   float32 // in dB, of a wall that falls or rises
	tilt    float32 // and the gain that it makes
	soft    [2]float32
}

func newGated() space {
	return &gated{first: newDiffuser(9), tank: newTank(11, 43), struck: 1, open: 1e6, part: 1, squash: 1, tilt: 1, sparks: newSparks(), player: newPlayer()}
}

// color is that of the big drums it was made for.
func (g *gated) color() [2]signal.Curve {
	return [2]signal.Curve{signal.Bell.At(600, 0.7, -8), signal.HighShelf.At(3500, 0.7, 6)}
}

func (g *gated) play(left, right, knobs []float32, _ *Context) {
	seconds := float32(len(left)) / Rate
	hold := knobs[0] / 1000
	loud, spark := g.player.next(left, right), g.sparks.next(left, right)
	g.open += seconds
	if g.struck += seconds; spark && g.struck > 0.1 {
		g.struck, g.most, g.swell = 0, 0, false
	}
	if g.heard += seconds; max(peakOf(left), peakOf(right)) == 0 {
		g.heard = 0
	}
	g.lately = max(g.lately+seconds/0.07*(loud-g.lately), knobs[2]-12)
	pace := float32(1)
	if loud < g.before {
		pace = 0.2
	}
	g.before += seconds / pace * (loud - g.before)
	if g.struck < 0.1 || g.heard < 0.05 || g.level > 0.001 {
		g.before = loud
	} else if loud > max(knobs[2], g.before+10) && loud < g.lately+1.5 && g.struck > 0.3 {
		// without a pick, a note that has grown and is nearly at its loudest opens it
		g.struck, g.most, g.swell = 0, 0, true
	}
	// a string is at its loudest a while after it is heard to be struck
	if over := loud - knobs[2]; (g.struck < 0.04 || g.swell && g.struck < 0.4) && over > 0 {
		if g.most == 0 {
			g.open = 0
		}
		g.most = max(g.most, g.player.peak)
		// a stroke that only just opens it does so for a shorter time
		g.part = min(0.3+over/24, 1)
	}
	soft := smoothing(damping(1.15 * knobs[4]))
	for side, samples := range [2][]float32{left, right} {
		for i, v := range samples {
			g.soft[side] += soft * (v - g.soft[side])
			samples[i] = g.soft[side]
		}
	}
	g.first.play(left, right, 0.7, 1.5)
	g.tank.play(left, right, tuning{size: 1, decay: 1.5, bass: 1.2, damp: damping(1.15 * knobs[4]), depth: 0.0003 * Rate, rate: 1, blur: 0.6})
	level := float32(0)
	if along := g.open / (hold * g.part); along < 1 {
		// what the tank loses meanwhile is made up for, so that a flat burst is flat;
		// others fall or rise both before they are squashed and after
		steep := knobs[3] * (along - 0.5)
		level = 1.1 * signal.Gain(min(28*g.open+0.5*steep, 15))
		g.slope = 0.2*steep - 0.0005*knobs[3]*knobs[3] // as loud as a whole
	}
	speed := seconds / 0.004
	if level < g.level {
		speed = 3 * seconds / (knobs[1] / 1000)
	}
	level = g.level + min(speed, 1)*(level-g.level)
	by := (level - g.level) / float32(len(left))
	// a long wall is as loud as a short one, on the whole
	even := signal.Exp2(-0.35 * signal.Log2(hold/0.42))
	// the wall is as flat as from a hard compressor, however hard the stroke, but
	// its waves stay whole
	g.ceiling += min(seconds/0.01, 1) * (max(min(1.2*even*g.most, 0.6), 0.001) - g.ceiling)
	g.loud = max(even*level*max(peakOf(left), peakOf(right)), g.loud*signal.Exp2(-seconds/0.05))
	squash := float32(1)
	if g.loud > 1e-6 {
		squash = g.ceiling / g.loud * signal.Tanh(g.loud/g.ceiling)
	}
	g.tilt += min(seconds/0.004, 1) * (signal.Gain(g.slope) - g.tilt)
	squash *= g.tilt
	more, most := (squash-g.squash)/float32(len(left)), 2.5*g.ceiling
	for i := range left {
		g.level += by
		g.squash += more
		gain := even * g.level * g.squash / most
		left[i] = most * signal.Tanh(gain*left[i])
		right[i] = most * signal.Tanh(gain*right[i])
	}
	g.level, g.squash = level, squash
}
