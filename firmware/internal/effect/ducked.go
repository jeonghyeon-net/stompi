package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	registerSpace("ducked-reverb", "Ducked Reverb", "A flood that jumps aside at every stroke and pours back in between", -2, newDucked,
		Parameter{Name: "amount", Title: "Duck", Unit: "dB", Max: 24, Default: 20},
		Parameter{Name: "threshold", Title: "Threshold", Unit: "dB", Min: -28, Max: -6, Default: -18},
		Parameter{Name: "release", Title: "Return", Unit: "ms", Min: 60, Max: 3000, Default: 600, Log: true},
		secondsKnob("decay", "Decay", 0.5, 12, 7),
		percentKnob("damping", "Damping", 0, 10),
		percentKnob("modulation", "Modulation", 0, 35),
		preDelayKnob(0), lowKnob(100), highKnob(12000, 12000), mixKnob(68))
}

// ducked pumps: each stroke throws the tail down at once, and it comes back in a
// swell while the note rings on.
type ducked struct {
	first  *diffuser
	tank   *tank
	sparks sparks
	player player
	since  float32 // seconds since the last stroke
	cut    float32 // of what the knob says, and more while it stays down
	level  float32
}

func newDucked() space {
	return &ducked{first: newDiffuser(41), tank: newTank(35, 140), sparks: newSparks(), player: newPlayer(), level: 1}
}

// color leaves room for the guitar in the middle.
func (d *ducked) color() [2]signal.Curve {
	return [2]signal.Curve{signal.Bell.At(700, 0.6, -9), signal.HighShelf.At(3000, 0.7, 3.5)}
}

func (d *ducked) play(left, right, knobs []float32, _ *Context) {
	seconds := float32(len(left)) / Rate
	loud, spark := d.player.next(left, right), d.sparks.next(left, right)
	d.first.play(left, right, 0.7, knobs[3])
	d.tank.play(left, right, tuning{size: 1, decay: knobs[3], bass: 1.1, damp: damping(knobs[4]), depth: moving(knobs[5]), rate: 0.8, blur: 0.6})
	if d.since += seconds; spark && d.since > 0.1 && loud > -45 {
		d.since = 0
	}
	// how far each note is above the threshold throws it down, a stroke by as much more
	over := (loud - knobs[1]) / 12
	if d.since < 0.03 {
		over++
	}
	// a deep one also holds it down for longer, and lets it come back as a swell
	// above where it was
	deep := knobs[0] * knobs[0] / 576
	hold := 0.15 + 0.85*deep // of its way back, before it moves
	d.cut -= 1000 * (1 + hold) * seconds / knobs[2]
	if over = min(over, 1); over > 0 {
		d.cut = max(d.cut, over*(1+hold))
	}
	d.cut = max(d.cut, 0)
	level := signal.Gain(6*deep - (knobs[0]+6*deep)*min(d.cut, 1))
	level = d.level + min(seconds/0.004, 1)*(level-d.level)
	ramp(left, right, d.level, level)
	d.level = level
}

// player follows how loud someone plays, so that a threshold is for loud and
// soft players alike.
type player struct {
	peak  float32
	usual float32 // in dB
}

func newPlayer() player { return player{usual: -18} }

// next returns how loud it is in dB, as if the player were usually at -21.5 dB.
func (p *player) next(left, right []float32) float32 {
	seconds := float32(len(left)) / Rate
	p.peak *= signal.Exp2(-seconds / 0.03)
	for i, v := range left {
		p.peak = max(p.peak, v, -v, right[i], -right[i])
	}
	loud := 6.0206 * signal.Log2(p.peak+1e-6)
	if loud > p.usual-24 {
		p.usual = max(p.usual+min(seconds/1.5, 1)*(loud-p.usual), -50)
	}
	return loud - p.usual - 21.5
}

// sparks hears strokes by their highs, which rise even where a distortion holds
// the loudness flat.
type sparks struct {
	filters [2]signal.StateVariable
	power   float32
	usual   float32 // in dB
}

func newSparks() (sparks sparks) {
	sparks.filters[0].Tune(4000, 0.54)
	sparks.filters[1].Tune(4000, 1.31)
	sparks.usual = -60
	return sparks
}

func (s *sparks) next(left, right []float32) bool {
	var power float32
	for i, v := range left {
		_, _, high := s.filters[0].Process(0.5 * (v + right[i]))
		_, _, high = s.filters[1].Process(high)
		power += high * high
	}
	power /= float32(len(left))
	seconds, speed := float32(len(left))/Rate, float32(0.003)
	if power < s.power {
		speed = 0.02
	}
	s.power += min(seconds/speed, 1) * (power - s.power)
	level := 3.0103 * signal.Log2(s.power+1e-9)
	rise := level - s.usual
	s.usual += min(seconds/0.06, 1) * rise
	return rise > 5
}
