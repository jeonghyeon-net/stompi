package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	registerSpace("bloom", "Bloom", "A tail that swells and brightens long after the note", -3.2, newBloom,
		secondsKnob("rise", "Rise", 0.1, 3, 1.2),
		secondsKnob("decay", "Decay", 0.4, 12, 5),
		percentKnob("damping", "Damping", 0, 20),
		percentKnob("modulation", "Modulation", 0, 35),
		preDelayKnob(0), lowKnob(100), highKnob(12000, 12000), mixKnob(60))
}

// bloom opens slowly behind the note, from a dark bud to a bright flower: a swell of
// echoes feeds a long, moving tank, so that the sound goes on growing after the string
// was struck, and then takes its time to fade.
type bloom struct {
	echoes *crowd
	petals [3][2]signal.OnePole
	first  *diffuser
	tank   *tank
}

func newBloom() space {
	bloom := &bloom{echoes: newCrowd(45, 3), first: newDiffuser(41), tank: newTank(50, 160)}
	for part, frequency := range [2]float32{350, 1500} {
		for side := range bloom.petals[part] {
			bloom.petals[part][side].Tune(frequency)
		}
	}
	return bloom
}

func (b *bloom) play(left, right, knobs []float32, _ *Context) {
	b.echoes.turn(knobs[0] * Rate)
	b.echoes.write(left, right, 0)
	// the first echoes are dark, the last ones bright
	swell := rising(30)
	var sum [2][slab]float32
	for part := range b.petals {
		b.echoes.play(left, right, func(at float32) float32 {
			if int(3*at) != part {
				return 0
			}
			return 0.45 * swell(at)
		})
		for side, samples := range [2][]float32{left, right} {
			for i, v := range samples {
				if part < 2 {
					v, _ = b.petals[part][side].Process(v)
				}
				sum[side][i] += v
			}
		}
	}
	copy(left, sum[0][:])
	copy(right, sum[1][:])
	b.first.play(left, right, 0.65, knobs[1])
	b.tank.play(left, right, tuning{size: 1, decay: knobs[1], bass: 1.1, damp: damping(knobs[2]), depth: moving(knobs[3]), rate: 0.9, blur: 0.6})
}
