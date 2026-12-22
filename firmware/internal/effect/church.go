package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	registerSpace("church", "Church", "Stone walls, far away and long", newChurch,
		percentKnob("size", "Size", 0, 60),
		secondsKnob("decay", "Decay", 0.5, 12, 5),
		percentKnob("flutter", "Flutter", 0, 50),
		percentKnob("distance", "Distance", 0, 50),
		percentKnob("damping", "Damping", 0, 68),
		preKnob(30), lowKnob(60), highKnob(6000), mixKnob(50))
}

// A church is stone, tall and far away: the sound flutters between two walls,
// from one side to the other, and the dark tail comes late, the later the
// farther one sits.
type church struct {
	arrival *crowd
	tank    *tank
	walls   [2]*signal.Ring
	at      [2]float32
	dull    [2]float32
}

func newChurch() space {
	return &church{arrival: newCrowd(16, 0.7), tank: newTank(80, 290),
		walls: [2]*signal.Ring{signal.NewRing(0.1 * Rate), signal.NewRing(0.1 * Rate)}}
}

func (h *church) play(l, r, p []float32, _ *Context) {
	n := len(l)
	size, distance := 0.3+0.007*p[0], p[3]/100
	// each wall hears the other one
	var a, b [slab]float32
	walls := [2][]float32{a[:n], b[:n]}
	for i, ring := range h.walls {
		to := size * [2]float32{0.083, 0.071}[i] * Rate
		if h.at[i] == 0 {
			h.at[i] = to
		}
		to = h.at[i] + min(max(0.02*(to-h.at[i]), -8), 8)
		ring.Read(walls[1-i], h.at[i]-float32(n), to-float32(n))
		h.at[i] = to
	}
	flutter := p[2] / 100
	k := smoothing(4500)
	gain := pass((h.at[0]+h.at[1])/2, p[1]/2)
	for i := range h.walls {
		var next [slab]float32
		dull := h.dull[i]
		for j, v := range walls[i] {
			dull += k * (gain*v - dull)
			// only one side starts it, so that it goes from wall to wall
			next[j] = dull + 0.5*(l[j]+r[j])*float32(1-i)
		}
		h.dull[i] = dull
		h.walls[i].Write(next[:n])
	}
	h.arrival.turn((0.05 + 0.6*distance) * size * Rate)
	h.arrival.write(l, r, 0)
	h.arrival.play(l, r, func(float32) float32 { return 0.28 })
	h.tank.play(l, r, tuning{size: size, decay: p[1], bass: 1.4, damp: damping(p[4]), depth: 0.0003 * Rate, rate: 0.3, blur: 0.5})
	for i, x := range [2][]float32{l, r} {
		for j := range x {
			x[j] += 2.4 * flutter * walls[i][j]
		}
	}
}
