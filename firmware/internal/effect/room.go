package effect

func init() {
	registerSpace("room", "Room", "Real walls around your amp", -6, newRoom,
		percentKnob("size", "Size", 0, 40),
		secondsKnob("decay", "Decay", 0.1, 3, 0.6),
		percentKnob("walls", "Hard walls", 0, 60),
		percentKnob("balance", "Early to late", 0, 50),
		percentKnob("diffusion", "Diffusion", 0, 50),
		preDelayKnob(0), lowKnob(130), highKnob(9000), mixKnob(25))
}

// A room is heard by its walls: single reflections first, from another place
// on each side, and a short dense tail behind them. Hard walls throw the
// highs back, soft ones swallow them.
type room struct {
	walls *crowd
	first *diffuser
	tank  *tank
	dull  [2]float32
	near  float32 // levels of the walls and of the tail
	far   float32
}

func newRoom() space {
	return &room{walls: newCrowd(9, 0.12), first: newDiffuser(17), tank: newTank(21, 79)}
}

func (r *room) play(left, right, knobs []float32, _ *Context) {
	size, hard := knobs[0]/100, knobs[2]/100
	var first, second [slab]float32
	early := [2][]float32{first[:len(left)], second[:len(left)]}
	r.walls.turn((0.012 + 0.1*size) * Rate)
	r.first.play(left, right, 0.0078*knobs[4], knobs[1])
	r.walls.write(left, right, 0)
	r.walls.play(early[0], early[1], func(at float32) float32 { return (0.35 + 0.65*hard) * (1.1 - 0.8*at) })

	damp := 500 + 15000*hard*hard
	r.tank.play(left, right, tuning{size: 0.35 + 0.65*size, decay: knobs[1], bass: 1, damp: damp,
		depth: 0.0002 * Rate, rate: 0.5, blur: 0.0065 * knobs[4]})
	near, far, pace := min(1, 2-knobs[3]/50), min(1, knobs[3]/50), smoothing(damp)
	ramp(left, right, r.far, far)
	ramp(early[0], early[1], r.near, near)
	r.near, r.far = near, far
	for side, samples := range [2][]float32{left, right} {
		dull := r.dull[side]
		for i, v := range early[side] {
			dull += pace * (v - dull)
			samples[i] += dull
		}
		r.dull[side] = dull
	}
}
