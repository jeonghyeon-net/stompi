package effect

func init() {
	registerSpace("bloom", "Bloom", "A reverb that opens up after the note", newBloom,
		secondsKnob("rise", "Rise", 0.1, 3, 1),
		secondsKnob("decay", "Decay", 0.4, 10, 4),
		percentKnob("damping", "Damping", 0, 40),
		percentKnob("modulation", "Modulation", 0, 60),
		preDelayKnob(0), lowKnob(120), highKnob(7000), mixKnob(55))
}

// bloom opens slowly behind the note: a swell of echoes feeds a long, moving
// tank, so that the sound goes on growing after the string was struck, and
// then takes its time to fade.
type bloom struct {
	echoes *crowd
	first  *diffuser
	tank   *tank
}

func newBloom() space { return &bloom{newCrowd(24, 3), newDiffuser(61), newTank(50, 160)} }

func (b *bloom) play(left, right, knobs []float32, _ *Context) {
	b.echoes.turn(knobs[0] * Rate)
	b.echoes.write(left, right, 0)
	swell := rising(30)
	b.echoes.play(left, right, func(at float32) float32 { return 0.6 * swell(at) })
	b.first.play(left, right, 0.7)
	b.tank.play(left, right, tuning{size: 1, decay: knobs[1], bass: 1.1, damp: damping(knobs[2]), depth: 1.5 * moving(knobs[3]), rate: 0.9, blur: 0.6})
}
