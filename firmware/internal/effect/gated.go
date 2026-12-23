package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	registerSpace("gated-reverb", "Gated Reverb", "A wall of sound that breaks off all at once", -0.5, newGated,
		Parameter{Name: "hold", Title: "Gate", Unit: "ms", Min: 60, Max: 1000, Default: 420, Log: true},
		Parameter{Name: "release", Title: "Release", Unit: "ms", Min: 25, Max: 1500, Default: 25, Log: true},
		Parameter{Name: "threshold", Title: "Threshold", Unit: "dB", Min: -42, Max: -14, Default: -38},
		Parameter{Name: "shape", Title: "Fall to rise", Unit: "%", Min: -100, Max: 100},
		percentKnob("damping", "Damping", 0, 15),
		preDelayKnob(0), lowKnob(80), highKnob(12000, 12000), mixKnob(68))
}

// gated is the burst of the eighties: every attack opens a dense, bright wall
// of sound that stays up for a time and then is cut off.
type gated struct {
	first   *diffuser
	tank    *tank
	strokes strokes
	onsets  int
	player  player
	struck  float32 // seconds since the last stroke
	most    float32 // the loudest of it, as a gain
	ceiling float32
	open    float32 // seconds since the wall went up
	part    float32 // of the time that the wall stays up
	level   float32
	soft    [2]float32
}

func newGated() space {
	return &gated{first: newDiffuser(9), tank: newTank(11, 43), struck: 1, open: 1e6, part: 1, strokes: newStrokes(), player: newPlayer()}
}

// color is that of the big drums it was made for.
func (g *gated) color() [2]signal.Curve {
	return [2]signal.Curve{signal.Bell.At(600, 0.7, -8), signal.HighShelf.At(3500, 0.7, 6)}
}

func (g *gated) play(left, right, knobs []float32, _ *Context) {
	seconds := float32(len(left)) / Rate
	hold := knobs[0] / 1000
	for i, v := range left {
		g.strokes.next(0.5 * (v + right[i]))
	}
	loud := g.player.next(left, right)
	g.open += seconds
	if g.struck += seconds; g.strokes.onsets != g.onsets {
		g.onsets, g.struck, g.most = g.strokes.onsets, 0, 0
	}
	// a string is at its loudest a while after it is heard to be struck
	if over := loud - knobs[2]; g.struck < 0.04 && over > 0 {
		if g.most == 0 {
			g.open = 0
		}
		g.most = max(g.most, g.player.peak)
		// a stroke that only just opens it does so for a shorter time
		g.part = min(0.35+over/20, 1)
	}
	soft := smoothing(damping(knobs[4]))
	for side, samples := range [2][]float32{left, right} {
		for i, v := range samples {
			g.soft[side] += soft * (v - g.soft[side])
			samples[i] = g.soft[side]
		}
	}
	g.first.play(left, right, 0.7, 1.5)
	g.tank.play(left, right, tuning{size: 1, decay: 1.5, bass: 1.2, damp: damping(knobs[4]), depth: 0.0003 * Rate, rate: 1, blur: 0.6})
	level := float32(0)
	if along := g.open / (hold * g.part); along < 1 {
		// what the tank loses meanwhile is made up for, so that a flat
		// burst is flat
		// as loud as a whole, however it falls or rises
		steep := 0.42 * knobs[3]
		decibels := 40*g.open + steep*(along-0.5) - 0.007*steep*steep
		level = 1.1 * signal.Gain(min(decibels, 15))
	}
	speed := seconds / 0.002
	if level < g.level {
		speed = 3 * seconds / (knobs[1] / 1000)
	}
	level = g.level + min(speed, 1)*(level-g.level)
	by := (level - g.level) / float32(len(left))
	// a long wall is as loud as a short one, on the whole
	even := signal.Exp2(-0.35 * signal.Log2(hold/0.42))
	// the wall is as flat as from a hard compressor, however hard the stroke
	g.ceiling += min(seconds/0.01, 1) * (max(min(1.2*even*g.most, 0.6), 0.001) - g.ceiling)
	for i := range left {
		g.level += by
		left[i] = g.ceiling * signal.Tanh(even*g.level/g.ceiling*left[i])
		right[i] = g.ceiling * signal.Tanh(even*g.level/g.ceiling*right[i])
	}
	g.level = level
}
