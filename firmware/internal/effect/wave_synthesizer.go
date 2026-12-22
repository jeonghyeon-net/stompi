package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "wave-synthesizer", Title: "Wave Synthesizer", Group: "filter",
		About: "Bends the strings into synthesizer waves",
		New:   func() Block { return newWaveSynthesizer() },
		Parameters: []Parameter{
			switchKnob("wave", "Wave", 0, "square", "pulse", "fold"),
			percentKnob("sub-octave", "Sub octave", 0, 50),
			frequencyKnob("cutoff", "Cutoff", 60, 4000, 200),
			percentKnob("resonance", "Resonance", 0, 60),
			{Name: "envelope", Title: "Envelope", Unit: "octaves", Min: -4, Max: 6, Default: 4},
			timeKnob("attack", "Attack", 1, 300, 5),
			timeKnob("decay", "Decay", 30, 2000, 250),
			{Name: "sustain", Title: "Sustain", Unit: "%", Max: 100, Default: 40},
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// wavesynth bends the string itself into the wave of an oscillator, so that
// it bends, slides and plays chords as the string does, and never misses a
// note. A sub octave turns over at every other period, as in the old analog
// dividers. Both go through a ladder that the playing opens.
type waveSynthesizer struct {
	follower
	fall                                           signal.Envelope
	sides                                          [2]waveSynthesizerSide
	mode                                           crossfade
	subOctave, cutoff, feedback, amount, hold, wet signal.Smooth
	wets                                           [MaxFrames]float32
}

type waveSynthesizerSide struct {
	first, second    signal.OnePole
	offset           signal.OnePole
	over             signal.Twice
	doubled          [2 * MaxFrames]float32
	level            [MaxFrames]float32
	ladder           ladder
	loud             signal.Envelope
	up               bool
	flip, edge, last float32
}

func newWaveSynthesizer() *waveSynthesizer {
	waveSynthesizer := &waveSynthesizer{mode: newCrossfade(0), follower: newFollower(), cutoff: signal.Smooth{Value: signal.Log2(200)}, subOctave: signal.Smooth{Value: 0.5},
		feedback: signal.Smooth{Value: 2.3}, amount: signal.Smooth{Value: 4}, hold: signal.Smooth{Value: 0.4}, wet: signal.Smooth{Value: 1}}
	for i := range waveSynthesizer.sides {
		waveSynthesizerSide := &waveSynthesizer.sides[i]
		waveSynthesizerSide.loud.Times(0.002, 0.08)
		waveSynthesizerSide.first.Tune(400)
		waveSynthesizerSide.second.Tune(400)
		waveSynthesizerSide.offset.Tune(25)
		waveSynthesizerSide.flip = 1
	}
	return waveSynthesizer
}

func (b *waveSynthesizer) Process(samples, knobs []float32, context *Context) {
	b.play([][]float32{samples}, knobs)
}
func (b *waveSynthesizer) ProcessStereo(left, right, knobs []float32, context *Context) {
	b.play([][]float32{left, right}, knobs)
}

// wave bends a string whose top is near 1.
func wave(kind int, sample float32) float32 {
	switch kind {
	case 0:
		return signal.Tanh(8 * sample)
	case 1:
		return signal.Tanh(10 * (sample - 0.45))
	}
	return signal.Sine(1.5 * sample)
}

func (b *waveSynthesizer) wave(sample, part float32) float32 {
	y := wave(b.mode.to, sample)
	if part < 1 {
		y = blend(wave(b.mode.from, sample), y, part)
	}
	return y
}

func (b *waveSynthesizer) play(sides [][]float32, knobs []float32) {
	b.times(knobs[5], 150)
	b.fall.Times(knobs[6]/1000, 0.1)
	b.mode.set(knobs[0])
	cutoff, feedback := signal.Log2(knobs[2]), 3.9*knobs[3]/100
	for i := range sides[0] {
		part := b.mode.next()
		heard := center(sides, i)
		// a slower follower catches up with the first, which shuts the ladder again
		contour := opened(4*b.next(heard)) - (1-b.hold.Next(knobs[7]/100))*opened(4*b.fall.Next(heard))
		at := b.cutoff.Next(cutoff) + b.amount.Next(knobs[4])*contour
		tuned := tuneLadder(signal.Exp2(at), b.feedback.Next(feedback))
		sub := b.subOctave.Next(knobs[1] / 100)
		b.wets[i] = b.wet.Next(knobs[8] / 100)
		for j, samples := range sides {
			waveSynthesizerSide := &b.sides[j]
			loud := waveSynthesizerSide.loud.Next(samples[i])
			low, _ := waveSynthesizerSide.first.Process(samples[i])
			low, _ = waveSynthesizerSide.second.Process(low)
			// what is quieter than -60 dB is not a note
			normal := 2 * low / (loud + 0.001)
			if waveSynthesizerSide.up && normal < -0.2 {
				waveSynthesizerSide.up = false
			} else if !waveSynthesizerSide.up && normal > 0.2 {
				waveSynthesizerSide.up, waveSynthesizerSide.flip = true, -waveSynthesizerSide.flip
			}
			waveSynthesizerSide.edge += 0.05 * (waveSynthesizerSide.flip - waveSynthesizerSide.edge)
			// so little is left above the filters that a line between two frames is enough
			u, v := b.wave(0.5*(waveSynthesizerSide.last+normal), part)+1.6*sub*waveSynthesizerSide.edge, b.wave(normal, part)+1.6*sub*waveSynthesizerSide.edge
			waveSynthesizerSide.last = normal
			waveSynthesizerSide.doubled[2*i], waveSynthesizerSide.doubled[2*i+1] = waveSynthesizerSide.ladder.process(0.5*u, tuned), waveSynthesizerSide.ladder.process(0.5*v, tuned)
			waveSynthesizerSide.level[i] = 2.2 * loud
		}
	}
	for j, samples := range sides {
		waveSynthesizerSide := &b.sides[j]
		var out [MaxFrames]float32
		waveSynthesizerSide.over.Down(out[:len(samples)], waveSynthesizerSide.doubled[:])
		waveSynthesizerSide.offset.HighPass(out[:len(samples)])
		for i, v := range samples {
			samples[i] = blend(v, waveSynthesizerSide.level[i]*out[i], b.wets[i])
		}
	}
}
