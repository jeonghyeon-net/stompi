package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	registerSpace("church", "Church", "Stone walls, far away and long", -5.2, newChurch,
		percentKnob("size", "Size", 0, 60),
		secondsKnob("decay", "Decay", 0.5, 12, 5),
		percentKnob("flutter", "Flutter", 0, 50),
		percentKnob("distance", "Distance", 0, 50),
		percentKnob("damping", "Damping", 0, 54),
		preDelayKnob(30), lowKnob(130), highKnob(6000), mixKnob(25))
}

// A church is stone, tall and far away: the sound flutters between two walls,
// from one side to the other, and the dark tail comes late, the later the
// farther one sits.
type church struct {
	first   *diffuser
	arrival *crowd
	tank    *tank
	walls   [2]*signal.Ring
	at      [2]float32
	dull    [2]float32
}

func newChurch() space {
	return &church{first: newDiffuser(47), arrival: newCrowd(16, 0.7), tank: newTank(80, 290),
		walls: [2]*signal.Ring{signal.NewRing(0.1 * Rate), signal.NewRing(0.1 * Rate)}}
}

func (h *church) play(left, right, knobs []float32, _ *Context) {
	count := len(left)
	size, distance := 0.3+0.007*knobs[0], knobs[3]/100
	h.first.play(left, right, 0.6, knobs[1])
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
	pace := smoothing(4500)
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
	h.arrival.turn((0.05 + 0.6*distance) * size * Rate)
	h.arrival.write(left, right, 0)
	h.arrival.play(left, right, func(float32) float32 { return 0.28 })
	h.tank.play(left, right, tuning{size: size, decay: knobs[1], bass: 1.4, damp: damping(knobs[4]), depth: 0.0005 * Rate, rate: 0.5, blur: 0.5})
	for i, samples := range [2][]float32{left, right} {
		for j := range samples {
			samples[j] += 2.4 * flutter * walls[i][j]
		}
	}
}
