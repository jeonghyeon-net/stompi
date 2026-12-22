package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "arpeggio", Title: "Arpeggio", Group: "pitch",
		About: "Plays a chord from each note, in time",
		New:   newArpeggio, Params: []Param{
			switchKnob("chord", "Chord", 1, "octaves", "major", "minor seventh", "fourths", "fifths", "whole tones"),
			switchKnob("pattern", "Pattern", 0, "up", "down", "up and down", "leaps", "random"),
			switchKnob("range", "Octaves", 0, "1", "2", "3"),
			sweepRate(1, 20, 8),
			{Name: "sync", Title: "Sync", Choices: Notes, Max: float32(len(Notes) - 1), Default: 11},
			percentKnob("gate", "Gate", 10, 75),
			percentKnob("glide", "Glide", 0, 0),
			percentKnob("mix", "Mix", 0, 85),
		}})
}

// arpeggios are the semitones that the steps go through in each octave.
var arpeggios = [...][]float32{{0}, {0, 4, 7}, {0, 3, 7, 10}, {0, 5, 10}, {0, 7}, {0, 2, 4, 6, 8, 10}}

// arpeggio plays what comes in at one pitch after another, in time, and
// starts again at each pick.
type arpeggio struct {
	tape     pitchTape
	head     pitchHead
	lfo      signal.Oscillator
	hz       signal.Smooth
	step     int
	onsets   int
	drift    drift
	target   float32 // semitones
	semi     float32
	open     float32 // how far the gate is
	wet, dry signal.Smooth
}

func newArpeggio() Block {
	return &arpeggio{tape: newPitchTape(), hz: signal.Smooth{Value: 8}, drift: drift{seed: 3}}
}

// height returns the semitones of a step; the last is the octave above.
func height(chord []float32, i int) float32 {
	return chord[i%len(chord)] + 12*float32(i/len(chord))
}

func (a *arpeggio) semitones(p []float32) float32 {
	chord := arpeggios[int(p[0]+0.5)]
	n := len(chord)*int(p[2]+1.5) + 1 // steps from the note to its last octave
	i := a.step
	switch int(p[1] + 0.5) {
	case 0:
		i %= n
	case 1:
		i = n - 1 - i%n
	case 2:
		i %= 2*n - 2
		i = min(i, 2*n-2-i)
	case 3: // low and high in turn, closing in
		i %= n
		if i%2 == 1 {
			i = n - 1 - i/2
		} else {
			i /= 2
		}
	case 4:
		i = min(int(a.drift.random()*float32(n)), n-1)
	}
	return height(chord, i)
}

func (a *arpeggio) Process(x, p []float32, c *Context) {
	hz := sweepTarget(p[3], p[4], c)
	wet, dry := balance(p[7])
	gate := p[5] / 100
	a.tape.tune(ratio(12 * (p[2] + 1)))
	for i, in := range x {
		a.tape.write(in)
		before := a.lfo.Phase
		phase := a.lfo.Next(a.hz.Next(hz))
		if a.onsets != a.tape.onsets {
			a.onsets, a.step, a.lfo.Phase = a.tape.onsets, 0, 0
			a.target = a.semitones(p)
		} else if phase < before {
			a.step++
			a.target = a.semitones(p)
		}
		// at most the glide lasts for about a step
		a.semi += min(1/(0.003*Rate+p[6]/100*0.6*Rate/a.hz.Value), 1) * (a.target - a.semi)
		open := float32(0)
		if phase < gate || gate > 0.99 {
			open = 1
		}
		a.open += 0.008 * (open - a.open)
		x[i] = a.dry.Next(dry)*in + a.wet.Next(wet)*a.open*a.head.next(&a.tape, ratio(a.semi))
	}
}
