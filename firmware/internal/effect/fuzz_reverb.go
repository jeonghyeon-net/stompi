package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	registerSpace("fuzz-reverb", "Fuzz Reverb", "Your clean guitar in front of a burning wall of sound", -2.5, newFuzzReverb,
		Parameter{Name: "fuzz", Title: "Fuzz", Unit: "dB", Max: 48, Default: 30},
		Parameter{Name: "tone", Title: "Tone", Unit: "Hz", Min: 500, Max: 9000, Default: 2800, Log: true},
		percentKnob("scoop", "Scoop", 0, 35),
		secondsKnob("decay", "Decay", 0.4, 8, 2.5),
		percentKnob("damping", "Damping", 0, 35),
		percentKnob("modulation", "Modulation", 0, 40),
		preDelayKnob(0), lowKnob(140), highKnob(7000), mixKnob(26))
}

// fuzzReverb puts the fuzz behind the reverb, where no chain can: the tail burns
// and holds on, and the guitar stays clean. A second, short smear behind the fuzz
// makes it a wall again.
type fuzzReverb struct {
	first *diffuser
	tank  *tank
	fuzz  [2]preamplifier
	thin  [2]signal.OnePole
	tone  [2]signal.StateVariable
	scoop [2]signal.StateVariable
	part  float32
	level float32
	last  *diffuser
}

func newFuzzReverb() space {
	reverb := &fuzzReverb{first: newDiffuser(37), tank: newTank(40, 140), last: newDiffuser(23)}
	for side := range reverb.fuzz {
		reverb.fuzz[side] = newPreamplifier(0.25)
		reverb.thin[side].Tune(160)
		reverb.scoop[side].Tune(520, 0.8)
	}
	return reverb
}

func (f *fuzzReverb) play(left, right, knobs []float32, _ *Context) {
	f.first.play(left, right, 0.7, knobs[3])
	f.tank.play(left, right, tuning{size: 1, decay: knobs[3], bass: 0.9, damp: damping(knobs[4]), depth: moving(knobs[5]), rate: 0.8, blur: 0.6})
	gain := signal.Gain(knobs[0])
	part := f.part + 0.1*(0.009*knobs[2]-f.part)
	step := (part - f.part) / float32(len(left))
	for side, samples := range [2][]float32{left, right} {
		f.thin[side].HighPass(samples)
		f.tone[side].Tune(knobs[1], 0.6)
		scoop := f.part
		for i, v := range f.fuzz[side].drive(samples, gain) {
			v, _, _ = f.tone[side].Process(v)
			_, band, _ := f.scoop[side].Process(v)
			scoop += step
			samples[i] = v - scoop/0.8*band
		}
	}
	f.part = part
	f.last.play(left, right, 0.55, 1)
}
