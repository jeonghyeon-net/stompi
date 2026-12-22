package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	registerSpace("gated-reverb", "Gated Reverb", "Big and then suddenly gone", -7.8, newGated,
		Parameter{Name: "hold", Title: "Gate", Unit: "ms", Min: 60, Max: 1000, Default: 300, Log: true},
		Parameter{Name: "release", Title: "Release", Unit: "ms", Min: 25, Max: 1500, Default: 25, Log: true},
		Parameter{Name: "threshold", Title: "Threshold", Unit: "dB", Min: -45, Max: -6, Default: -36},
		Parameter{Name: "shape", Title: "Fall to rise", Unit: "%", Min: -100, Max: 100},
		percentKnob("damping", "Damping", 0, 15),
		preDelayKnob(0), lowKnob(120), highKnob(12000), mixKnob(30))
}

// gated is the burst of the eighties: every attack opens a dense, bright wall
// of sound that stays up for a time and then is cut off.
type gated struct {
	first  *diffuser
	tank   *tank
	attack attack
	open   float32 // seconds since the last attack
	level  float32
}

func newGated() space {
	return &gated{first: newDiffuser(9), tank: newTank(11, 43), open: 1e6, attack: attack{since: 1}}
}

func (g *gated) play(left, right, knobs []float32, _ *Context) {
	seconds := float32(len(left)) / Rate
	hold := knobs[0] / 1000
	if g.open += seconds; g.attack.next(left, right, signal.Gain(knobs[2])) {
		g.open = 0
	}
	g.first.play(left, right, 0.7, 1.5)
	g.tank.play(left, right, tuning{size: 1, decay: 1.5, bass: 1.2, damp: damping(knobs[4]), depth: 0.0003 * Rate, rate: 1, blur: 0.6})
	level := float32(0)
	if along := g.open / hold; along < 1 {
		// what the tank loses meanwhile is made up for, so that a flat
		// burst is flat
		// as loud as a whole, however it falls or rises
		steep := 0.3 * knobs[3]
		decibels := 40*g.open + steep*(along-0.5) - 0.007*steep*steep
		level = 0.9 * signal.Gain(min(decibels, 15))
	}
	speed := seconds / 0.002
	if level < g.level {
		speed = 3 * seconds / (knobs[1] / 1000)
	}
	level = g.level + min(speed, 1)*(level-g.level)
	ramp(left, right, g.level, level)
	g.level = level
}

// attack hears notes being struck.
type attack struct{ fast, slow, since float32 }

// next reports whether a note above a level begins in this block.
func (a *attack) next(left, right []float32, threshold float32) bool {
	var loud float32
	for i, v := range left {
		loud = max(loud, v, -v, right[i], -right[i])
	}
	seconds := float32(len(left)) / Rate
	a.fast = max(loud, a.fast*signal.Exp2(-seconds/0.012))
	struck := a.fast > threshold && a.fast > 1.5*a.slow && a.since > 0.06
	a.slow += min(seconds/0.03, 1) * (a.fast - a.slow)
	if a.since += seconds; struck {
		a.since, a.slow = 0, a.fast
	}
	return struck
}
