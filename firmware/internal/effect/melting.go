package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	registerSpace("melting-reverb", "Melting Reverb", "A tail that slides away, down or up", 3.8, newMelting,
		Parameter{Name: "slide", Title: "Slide", Unit: "%", Min: -100, Max: 100, Default: -40},
		secondsKnob("decay", "Decay", 1.2, 10, 4),
		percentKnob("damping", "Damping", 0, 20),
		percentKnob("diffusion", "Diffusion", 0, 80),
		preDelayKnob(0), lowKnob(130), highKnob(8000), mixKnob(32))
}

// melting is a hall in which nothing stays in tune: each time that the sound comes
// round it has slid on by a part of a tone, down or up.
type melting struct {
	first  *diffuser
	last   *diffuser // the grains come late, so the first echoes go by them
	tank   *tank
	voices [8]shimmerVoice
}

func newMelting() space {
	melting := &melting{first: newDiffuser(41), last: newDiffuser(61), tank: newTank(45, 130)}
	for c := range melting.voices {
		melting.voices[c].at = 0.12 * float32(c)
		melting.tank.lines[c] = signal.NewRing(int(melting.tank.lengths[c] + 2*deepest + shimmerGrain + shimmerStep*(2*shimmerSearch+shimmerCompare)))
	}
	return melting
}

func (m *melting) play(left, right, knobs []float32, _ *Context) {
	count := len(left)
	m.first.play(left, right, 0.0085*knobs[3], knobs[1])
	m.tank.read(count, tuning{size: 1, decay: knobs[1], bass: 1, damp: damping(1.5 * knobs[2]), depth: 0.0004 * Rate, rate: 0.7, blur: 0.0075 * knobs[3]})
	slide := ratio(2.5 * knobs[0] / 100)
	// the grain makes the way longer, and two heads that slide are softer than one
	lost := pass(shimmerGrain/2, knobs[1]) * (1 + 0.12*min(max(knobs[0], -knobs[0])/20, 1))
	for c := range m.voices {
		output := m.tank.outputs[c][:count]
		clear(output)
		m.voices[c].play(output, m.tank.lines[c], m.tank.at[c], slide)
		for i := range output {
			output[i] *= lost
		}
	}
	var early [2][slab]float32
	copy(early[0][:], left)
	copy(early[1][:], right)
	m.tank.write(left, right)
	for i := range left {
		left[i] += 0.3 * early[0][i]
		right[i] += 0.3 * early[1][i]
	}
	m.last.play(left, right, 0.0085*knobs[3], knobs[1])
}
