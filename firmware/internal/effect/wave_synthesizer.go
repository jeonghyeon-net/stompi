package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "wave-synthesizer", Title: "Wave Synthesizer", Group: "filter",
		About: "Bends the strings into synthesizer waves",
		New:   func() Block { return newWaveSynthesizer() },
		Parameters: []Parameter{
			switchKnob("wave", "Wave", 0, "square", "pulse", "fold"),
			percentKnob("sub-octave", "Sub octave", 0, 55),
			frequencyKnob("cutoff", "Cutoff", 60, 4000, 300),
			percentKnob("resonance", "Resonance", 0, 60),
			{Name: "envelope", Title: "Envelope", Unit: "octaves", Min: -4, Max: 6, Default: 5},
			timeKnob("attack", "Attack", 5, 2000, 10),
			timeKnob("decay", "Decay", 30, 3000, 250),
			{Name: "sustain", Title: "Sustain", Unit: "%", Max: 100, Default: 25},
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// waveSynthesizer bends the string itself into the wave of an oscillator, so that
// it bends, slides and plays chords as the string does, and never misses a
// note. The strings of a chord would blur each other in one wave, so there it
// bends narrow bands, each of its own. A sub octave turns over at every other
// period, as in the old analog dividers, in a chord under every string.
// All go through a ladder that the playing opens.
type waveSynthesizer struct {
	follower
	gesture                                        gesture
	sides                                          [2]waveSynthesizerSide
	mode                                           crossfade
	subOctave, cutoff, feedback, amount, hold, wet signal.Smooth
	wets                                           [MaxFrames]float32
	frequency                                      float32 // where the ladder is, for the tests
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
	since, period    int     // frames in this wave, and in the last
	steady           float32 // how alike they are, from 0 to 1
	strands          strands
	picks            picks
	chord            float32 // how much of the strands to hear, from 0 to 1
}

// strands are narrow bands of a sound, a few half steps apart, each bent into a
// wave as loud as the band. They take every fourth frame.
type strands struct {
	first, second [24]complex64 // the state of two resonators in a row
	half          [24]complex64 // turns half as fast
	frames        int
	from, to      float32
}

const strandEvery = 4

var strandPoles, strandGains = func() (poles [24]complex64, gains [24]complex64) {
	for i := range poles {
		const narrow = 16 // the frequency over the width
		frequency := 80 * math.Pow(900.0/80, float64(i)/float64(len(poles)-1))
		turn := math.Pi * frequency * strandEvery / Rate
		sine, cosine := math.Sincos(2 * turn)
		size := math.Exp(-turn / narrow)
		poles[i], gains[i] = complex64(complex(size*cosine, size*sine)), complex64(complex(1.5*turn/narrow, 0))
	}
	return poles, gains
}()

func newWaveSynthesizer() *waveSynthesizer {
	waveSynthesizer := &waveSynthesizer{mode: newCrossfade(0), follower: newFollower(), gesture: newGesture(), cutoff: signal.Smooth{Value: signal.Log2(300)}, subOctave: signal.Smooth{Value: 0.55},
		feedback: signal.Smooth{Value: 2.3}, amount: signal.Smooth{Value: 5}, hold: signal.Smooth{Value: 0.25}, wet: signal.Smooth{Value: 1}}
	for i := range waveSynthesizer.sides {
		side := &waveSynthesizer.sides[i]
		side.loud.Times(0.002, 0.08)
		side.first.Tune(400)
		side.second.Tune(400)
		side.offset.Tune(25)
		side.flip = 1
	}
	return waveSynthesizer
}

func (b *waveSynthesizer) Process(samples, knobs []float32, context *Context) {
	b.play([][]float32{samples}, knobs, context)
}
func (b *waveSynthesizer) ProcessStereo(left, right, knobs []float32, context *Context) {
	b.play([][]float32{left, right}, knobs, context)
}

// wave bends a string whose top is near 1.
func wave(kind int, sample float32) float32 {
	switch kind {
	case 0:
		return signal.Tanh(6 * sample)
	case 1:
		return signal.Tanh(12 * (sample - 0.65))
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

// strand returns the bands of a sound in the waves of the moment.
func (b *waveSynthesizer) strand(s *strands, sample, part, sub float32, heard bool) float32 {
	if s.frames++; s.frames%strandEvery == 0 {
		s.from, s.to = s.to, 0
		for i, pole := range strandPoles {
			s.first[i] = pole*s.first[i] + strandGains[i]*complex(sample, 0)
			s.second[i] = pole*s.second[i] + strandGains[i]*s.first[i]
			across, along := real(s.second[i]), imag(s.second[i])
			if size := float32(math.Sqrt(float64(across*across + along*along))); heard && size > 1e-6 {
				across /= size
				s.to += size * b.wave(across, part)
				if sub > 0.001 {
					// half the angle, on the side where it was
					cosine, sine := float32(math.Sqrt(float64(max(1+across, 0)/2))), float32(math.Sqrt(float64(max(1-across, 0)/2)))
					if along < 0 {
						sine = -sine
					}
					if before := s.half[i]; cosine*real(before)+sine*imag(before) < 0 {
						cosine, sine = -cosine, -sine
					}
					s.half[i] = complex(cosine, sine)
					s.to += 1.5 * sub * size * signal.Tanh(3*cosine)
				}
			}
		}
	}
	return s.from + (s.to-s.from)*float32(s.frames%strandEvery)/strandEvery
}

func (b *waveSynthesizer) play(sides [][]float32, knobs []float32, context *Context) {
	b.gesture.deaf = context.New
	b.times(0.5, 150)
	b.gesture.times(knobs[5], knobs[6])
	b.mode.set(knobs[0])
	cutoff, feedback := signal.Log2(knobs[2]), 3.9*knobs[3]/100
	for i := range sides[0] {
		part := b.mode.next()
		heard := center(sides, i)
		hold := b.hold.Next(knobs[7] / 100)
		contour := opened(4*b.next(heard)) * (hold + (1-hold)*b.gesture.next(heard))
		b.frequency = signal.Exp2(b.cutoff.Next(cutoff) + b.amount.Next(knobs[4])*contour)
		tuned := tuneLadder(b.frequency, b.feedback.Next(feedback))
		sub := b.subOctave.Next(knobs[1] / 100)
		b.wets[i] = b.wet.Next(knobs[8] / 100)
		for j, samples := range sides {
			side := &b.sides[j]
			loud := side.loud.Next(samples[i])
			low, _ := side.first.Process(samples[i])
			low, _ = side.second.Process(low)
			// what is quieter than -60 dB is not a note
			up := 2 / (loud + 0.001)
			normal := up * low
			side.since++
			if side.up && normal < -0.2 {
				side.up = false
			} else if !side.up && normal > 0.2 {
				side.up, side.flip = true, -side.flip
				// a chord has no period, and a sub octave of it would only rumble
				want := float32(0)
				if r := float32(side.since) / float32(side.period+1); r > 0.9 && r < 1.1 {
					want = 1
				}
				side.steady += 0.15 * (want - side.steady)
				side.since, side.period = 0, side.since
			}
			side.edge += 0.05 * (side.flip*side.steady*side.steady - side.edge)
			side.picks.next(samples[i])
			if side.picks.gap < Rate/40 { // the bands take a while to hear a pick
				side.chord *= 0.99
			} else if side.steady < 0.8 {
				side.chord += 0.0007 * (1 - side.chord)
			} else {
				side.chord -= 0.0007 * side.chord
			}
			// so little is left above the filters that a line between two
			// frames is enough
			under := 2.2*sub*side.edge + 1.4*side.chord*up*b.strand(&side.strands, low, part, sub, side.chord > 0.001)
			u, v := (1-side.chord)*b.wave(0.5*(side.last+normal), part)+under, (1-side.chord)*b.wave(normal, part)+under
			side.last = normal
			side.doubled[2*i], side.doubled[2*i+1] = side.ladder.process(0.5*u, tuned), side.ladder.process(0.5*v, tuned)
			side.level[i] = 1.9 * loud
		}
	}
	for j, samples := range sides {
		side := &b.sides[j]
		var out [MaxFrames]float32
		side.over.Down(out[:len(samples)], side.doubled[:])
		side.offset.HighPass(out[:len(samples)])
		for i, v := range samples {
			samples[i] = blend(v, side.level[i]*out[i], b.wets[i])
		}
	}
}
