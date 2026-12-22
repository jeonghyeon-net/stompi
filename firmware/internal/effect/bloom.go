package effect

func init() {
	registerSpace("bloom", "Bloom", "A reverb that opens up after the note", newBloom,
		secondsKnob("rise", "Rise", 0.1, 3, 1),
		secondsKnob("decay", "Decay", 0.4, 10, 4),
		percentKnob("damping", "Damping", 0, 40),
		percentKnob("modulation", "Modulation", 0, 60),
		preKnob(0), lowKnob(120), highKnob(7000), mixKnob(55))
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

func (b *bloom) play(l, r, p []float32, _ *Context) {
	b.echoes.turn(p[0] * Rate)
	b.echoes.write(l, r, 0)
	swell := rising(30)
	b.echoes.play(l, r, func(at float32) float32 { return 0.6 * swell(at) })
	b.first.play(l, r, 0.7)
	b.tank.play(l, r, tuning{size: 1, decay: p[1], bass: 1.1, damp: damping(p[2]), depth: 1.5 * moving(p[3]), rate: 0.9, blur: 0.6})
}
