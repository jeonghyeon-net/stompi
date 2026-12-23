package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "arpeggio", Title: "Arpeggio", Group: "pitch",
		About: "Plays a chord from each note, in time",
		New:   newArpeggio, Parameters: []Parameter{
			switchKnob("chord", "Chord", 4, "octaves", "major", "minor seventh", "fourths", "fifths", "whole tones"),
			switchKnob("pattern", "Pattern", 0, "up", "down", "up and down", "leaps", "random"),
			switchKnob("range", "Octaves", 1, "1", "2", "3"),
			sweepRate(1, 20, 8),
			{Name: "sync", Title: "Sync", Choices: Notes, Max: float32(len(Notes) - 1), Default: 11},
			percentKnob("gate", "Gate", 10, 60),
			percentKnob("glide", "Glide", 0, 0),
			percentKnob("mix", "Mix", 0, 85),
		}})
}

// arpeggios are the semitones that the steps go through in each octave.
var arpeggios = [...][]float32{{0}, {0, 4, 7}, {0, 3, 7, 10}, {0, 10, 5, 15}, {0, 7}, {0, 2, 4, 6, 8, 10}}

// arpeggio plays what comes in at one pitch after another, in time, and
// starts again at each pick.
type arpeggio struct {
	tape       pitchTape
	head       pitchHead
	oscillator signal.Oscillator
	frequency  signal.Smooth
	step       int
	onsets     int
	drift      drift
	target     float32 // semitones
	now        float32
	open       float32 // how far the gate is
	wet, dry   signal.Smooth
}

func newArpeggio() Block {
	return &arpeggio{tape: newPitchTape(), frequency: signal.Smooth{Value: 8}, drift: drift{seed: 3}}
}

// height returns the semitones of a step; the last is the octave above.
func height(chord []float32, index int) float32 {
	return chord[index%len(chord)] + 12*float32(index/len(chord))
}

func (a *arpeggio) semitones(knobs []float32) float32 {
	chord := arpeggios[int(knobs[0]+0.5)]
	count := len(chord)*int(knobs[2]+1.5) + 1 // steps from the note to its last octave
	index := a.step
	switch int(knobs[1] + 0.5) {
	case 0:
		index %= count
	case 1:
		index = count - 1 - index%count
	case 2:
		index %= 2*count - 2
		index = min(index, 2*count-2-index)
	case 3: // low and high in turn, closing in
		index %= count
		if index%2 == 1 {
			index = count - 1 - index/2
		} else {
			index /= 2
		}
	case 4:
		index = min(int(a.drift.random()*float32(count)), count-1)
	}
	return height(chord, index)
}

func (a *arpeggio) Process(samples, knobs []float32, context *Context) {
	frequency := sweepTarget(knobs[3], knobs[4], context)
	wet, dry := even(knobs[7])
	gate := knobs[5] / 100
	chord := arpeggios[int(knobs[0]+0.5)]
	a.tape.tune(ratio(12*knobs[2] + max(chord[len(chord)-1], 12)))
	for i, in := range samples {
		a.tape.write(in)
		before := a.oscillator.Phase
		phase := a.oscillator.Next(a.frequency.Next(frequency))
		if a.onsets != a.tape.onsets {
			a.onsets, a.step, a.oscillator.Phase = a.tape.onsets, 0, 0
			a.target = a.semitones(knobs)
		} else if phase < before {
			a.step++
			a.target = a.semitones(knobs)
		}
		// at most the glide lasts for about a step
		a.now += min(1/(0.0003*Rate+knobs[6]/100*0.6*Rate/a.frequency.Value), 1) * (a.target - a.now)
		open := float32(0)
		if phase < gate || gate > 0.99 {
			open = 1
		}
		a.open += 0.008 * (open - a.open)
		samples[i] = a.dry.Next(dry)*in + a.wet.Next(wet)*a.open*a.head.next(&a.tape, ratio(a.now))
	}
}
