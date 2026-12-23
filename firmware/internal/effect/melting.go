package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	registerSpace("melting-reverb", "Melting Reverb", "A tail that slides away, down or up", 5.3, newMelting,
		Parameter{Name: "slide", Title: "Slide", Unit: "%", Min: -100, Max: 100, Default: -60},
		secondsKnob("decay", "Decay", 1.2, 12, 5),
		percentKnob("damping", "Damping", 0, 20),
		percentKnob("diffusion", "Diffusion", 0, 80),
		preDelayKnob(0), lowKnob(100), highKnob(12000, 7000), mixKnob(64))
}

// melting is a hall in which nothing stays in tune: each time that the sound comes
// round it has slid on by a part of a tone, down or up, and by more on a longer way,
// so that all of it slides together.
type melting struct {
	first  *diffuser
	last   *diffuser // the grains come late, so the first echoes go by them
	tank   *tank
	voices [8]shimmerVoice
	dull   [2]float32
	near   float32 // levels of the note itself and of what melts
	far    float32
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
	pace := smoothing(damping(knobs[2] / 2))
	for side, samples := range [2][]float32{left, right} {
		dull := m.dull[side]
		for i, v := range samples {
			dull += pace * (v - dull)
			samples[i] = dull
		}
		m.dull[side] = dull
	}
	m.first.play(left, right, 0.0085*knobs[3], knobs[1])
	m.tank.read(count, tuning{size: 1, decay: knobs[1], bass: 1, damp: damping(1.5 * knobs[2]), depth: 0.0004 * Rate, rate: 0.7, blur: 0.0075 * knobs[3]})
	slide := 8 * knobs[0] * max(knobs[0], -knobs[0]) / 10000 // semitones a second
	if max(slide, -slide) < 0.02 {
		slide = 0 // grains this slow would never end
	}
	// the grain makes the way longer, and two heads that slide are softer than one
	lost := pass(shimmerGrain/2, knobs[1]) * (1 + 0.12*min(max(slide, -slide)/2, 1))
	for c := range m.voices {
		output := m.tank.outputs[c][:count]
		clear(output)
		m.voices[c].play(output, m.tank.lines[c], m.tank.at[c], ratio(slide*(m.tank.at[c]+shimmerGrain/2)/Rate))
		for i := range output {
			output[i] *= lost
		}
	}
	var early [2][slab]float32
	copy(early[0][:], left)
	copy(early[1][:], right)
	m.tank.write(left, right)
	// with no diffusion the note itself stands in front of what melts
	bare := 1 - knobs[3]/100
	near, far := 0.22+0.6*bare, 1-0.6*bare
	ramp(left, right, m.far, far)
	ramp(early[0][:count], early[1][:count], m.near, near)
	m.near, m.far = near, far
	for i := range left {
		left[i] += early[0][i]
		right[i] += early[1][i]
	}
	m.last.play(left, right, 0.0085*knobs[3], knobs[1])
}
