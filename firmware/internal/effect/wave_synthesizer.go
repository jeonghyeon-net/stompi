package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "wave-synthesizer", Title: "Wave Synthesizer", Group: "filter",
		About: "Bends the strings into synthesizer waves",
		New:   func() Block { return newWavesynth() },
		Params: []Param{
			switchKnob("wave", "Wave", 0, "square", "pulse", "fold"),
			percentKnob("sub-octave", "Sub octave", 0, 50),
			hzKnob("cutoff", "Cutoff", 60, 4000, 200),
			percentKnob("resonance", "Resonance", 0, 60),
			{Name: "envelope", Title: "Envelope", Unit: "octaves", Min: -4, Max: 6, Default: 4},
			msKnob("attack", "Attack", 1, 300, 5),
			msKnob("decay", "Decay", 30, 2000, 250),
			{Name: "sustain", Title: "Sustain", Unit: "%", Max: 100, Default: 40},
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// wavesynth bends the string itself into the wave of an oscillator, so that
// it bends, slides and plays chords as the string does, and never misses a
// note. A sub octave turns over at every other period, as in the old analog
// dividers. Both go through a ladder that the playing opens.
type wavesynth struct {
	follower
	fall                                     signal.Envelope
	sides                                    [2]wavesynthSide
	mode                                     crossfade
	sub, cutoff, feedback, amount, hold, wet signal.Smooth
	wets                                     [MaxFrames]float32
}

type wavesynthSide struct {
	first, second    signal.OnePole
	dc               signal.OnePole
	over             signal.Twice
	doubled          [2 * MaxFrames]float32
	level            [MaxFrames]float32
	ladder           ladder
	loud             signal.Envelope
	up               bool
	flip, edge, last float32
}

func newWavesynth() *wavesynth {
	b := &wavesynth{mode: newCrossfade(0), follower: newFollower(), cutoff: signal.Smooth{Value: signal.Log2(200)}, sub: signal.Smooth{Value: 0.5},
		feedback: signal.Smooth{Value: 2.3}, amount: signal.Smooth{Value: 4}, hold: signal.Smooth{Value: 0.4}, wet: signal.Smooth{Value: 1}}
	for i := range b.sides {
		s := &b.sides[i]
		s.loud.Times(0.002, 0.08)
		s.first.Tune(400)
		s.second.Tune(400)
		s.dc.Tune(25)
		s.flip = 1
	}
	return b
}

func (b *wavesynth) Process(x, p []float32, c *Context)          { b.play([][]float32{x}, p) }
func (b *wavesynth) ProcessStereo(l, r, p []float32, c *Context) { b.play([][]float32{l, r}, p) }

// wave bends a string whose top is near 1.
func wave(kind int, x float32) float32 {
	switch kind {
	case 0:
		return signal.Tanh(8 * x)
	case 1:
		return signal.Tanh(10 * (x - 0.45))
	}
	return signal.Sine(1.5 * x)
}

func (b *wavesynth) wave(x, t float32) float32 {
	y := wave(b.mode.to, x)
	if t < 1 {
		y = blend(wave(b.mode.from, x), y, t)
	}
	return y
}

func (b *wavesynth) play(sides [][]float32, p []float32) {
	b.times(p[5], 150)
	b.fall.Times(p[6]/1000, 0.1)
	b.mode.set(p[0])
	cutoff, feedback := signal.Log2(p[2]), 3.9*p[3]/100
	for i := range sides[0] {
		t := b.mode.next()
		heard := center(sides, i)
		// a slower follower catches up with the first, which shuts the ladder again
		contour := opened(4*b.next(heard)) - (1-b.hold.Next(p[7]/100))*opened(4*b.fall.Next(heard))
		at := b.cutoff.Next(cutoff) + b.amount.Next(p[4])*contour
		tuned := tuneLadder(signal.Exp2(at), b.feedback.Next(feedback))
		sub := b.sub.Next(p[1] / 100)
		b.wets[i] = b.wet.Next(p[8] / 100)
		for j, x := range sides {
			s := &b.sides[j]
			loud := s.loud.Next(x[i])
			low, _ := s.first.Process(x[i])
			low, _ = s.second.Process(low)
			// what is quieter than -60 dB is not a note
			n := 2 * low / (loud + 0.001)
			if s.up && n < -0.2 {
				s.up = false
			} else if !s.up && n > 0.2 {
				s.up, s.flip = true, -s.flip
			}
			s.edge += 0.05 * (s.flip - s.edge)
			// so little is left above the filters that a line between two frames is enough
			u, v := b.wave(0.5*(s.last+n), t)+1.6*sub*s.edge, b.wave(n, t)+1.6*sub*s.edge
			s.last = n
			s.doubled[2*i], s.doubled[2*i+1] = s.ladder.process(0.5*u, tuned), s.ladder.process(0.5*v, tuned)
			s.level[i] = 2.2 * loud
		}
	}
	for j, x := range sides {
		s := &b.sides[j]
		var out [MaxFrames]float32
		s.over.Down(out[:len(x)], s.doubled[:])
		s.dc.HighPass(out[:len(x)])
		for i, v := range x {
			x[i] = blend(v, s.level[i]*out[i], b.wets[i])
		}
	}
}
