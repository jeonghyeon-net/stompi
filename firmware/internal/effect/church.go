package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	registerSpace("church", "Church", "Stone walls, far away and long", -7.3, newChurch,
		percentKnob("size", "Size", 0, 80),
		secondsKnob("decay", "Decay", 0.5, 14, 9),
		percentKnob("flutter", "Flutter", 0, 40),
		percentKnob("distance", "Distance", 0, 60),
		percentKnob("damping", "Damping", 0, 50),
		preDelayKnob(80), lowKnob(50), highKnob(12000, 1600), mixKnob(63))
}

// A church is stone, tall and far away: the sound flutters between two walls,
// from one side to the other, and the dark tail comes late, the later and darker
// the farther one sits.
type church struct {
	first   *diffuser
	arrival *crowd
	tank    *tank
	walls   [2]*signal.Ring
	at      [2]float32
	dull    [2]float32
	air     [2]float32
}

func newChurch() space {
	return &church{first: newDiffuser(47), arrival: newCrowd(16, 1.1), tank: newTank(80, 290),
		walls: [2]*signal.Ring{signal.NewRing(0.1 * Rate), signal.NewRing(0.1 * Rate)}}
}

// color is the boom of the vault, and the light that its windows let in when the
// high cut is open.
func (h *church) color() [2]signal.Curve {
	return [2]signal.Curve{signal.LowShelf.At(200, 0.8, 7), signal.HighShelf.At(2000, 0.7, 12)}
}

func (h *church) play(left, right, knobs []float32, _ *Context) {
	count := len(left)
	size, distance := 0.3+0.007*knobs[0], knobs[3]/100
	// the air on the way takes the highs
	air := smoothing(16000 * signal.Exp2(-5*distance))
	for side, samples := range [2][]float32{left, right} {
		for i, v := range samples {
			h.air[side] += air * (v - h.air[side])
			samples[i] = h.air[side]
		}
	}
	h.first.play(left, right, 0.5, knobs[1])
	// each wall hears the other one
	var first, second [slab]float32
	walls := [2][]float32{first[:count], second[:count]}
	for i, ring := range h.walls {
		to := size * [2]float32{0.083, 0.071}[i] * Rate
		if h.at[i] == 0 {
			h.at[i] = to
		}
		to = h.at[i] + min(max(0.02*(to-h.at[i]), -8), 8)
		ring.Read(walls[1-i], h.at[i]-float32(count), to-float32(count))
		h.at[i] = to
	}
	flutter := knobs[2] / 100
	pace := smoothing(12000 * signal.Exp2(-0.045*knobs[4]))
	gain := pass((h.at[0]+h.at[1])/2, knobs[1]/2)
	for i := range h.walls {
		var next [slab]float32
		dull := h.dull[i]
		for j, v := range walls[i] {
			dull += pace * (gain*v - dull)
			// only one side starts it, so that it goes from wall to wall
			next[j] = dull + 0.5*(left[j]+right[j])*float32(1-i)
		}
		h.dull[i] = dull
		h.walls[i].Write(next[:count])
	}
	h.arrival.turn((0.03 + distance) * size * Rate)
	h.arrival.write(left, right, 0)
	h.arrival.play(left, right, func(float32) float32 { return 0.28 })
	h.tank.play(left, right, tuning{size: size, decay: knobs[1], bass: 1.4, damp: damping(knobs[4]), depth: 0.0005 * Rate, rate: 0.5, blur: 0.5})
	even := 1 / root(1.7*flutter) // as loud with it as without
	for i, samples := range [2][]float32{left, right} {
		for j, v := range samples {
			samples[j] = even * ((1-0.5*flutter)*v + 4*flutter*walls[i][j])
		}
	}
}
