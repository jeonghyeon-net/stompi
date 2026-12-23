package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "polyphonic-octave", Title: "Octave Organ", Group: "pitch",
		About: "Octaves of whole chords, like an organ",
		New:   newPolyphonicOctave, Parameters: []Parameter{
			percentKnob("dry", "Dry", 0, 25),
			percentKnob("sub-octave", "One down", 0, 60),
			percentKnob("up", "One up", 0, 48),
			percentKnob("up2", "Two up", 0, 45),
			{Name: "attack", Title: "Attack", Unit: "ms", Min: 5, Max: 2000, Default: 60, Log: true},
			{Name: "tone", Title: "Tone", Unit: "Hz", Min: 200, Max: 5000, Default: 5000, Log: true},
		}})
}

// polyphonicOctave plays chords an octave down, one up and two up, like the
// stops of an organ, which swell whenever a string is picked.
type polyphonicOctave struct {
	tape        pitchTape
	voices      [3]pitchVoice
	levels      [3]signal.Smooth
	level, slow float32 // of the guitar, and that rising no faster than the attack
	swell       float32
	onsets      int
	tone        [2]signal.StateVariable
	frequency   float32 // log2, smoothed
	dry         signal.Smooth
}

func newPolyphonicOctave() Block {
	tape := newChordTape()
	tape.tune(4)
	return &polyphonicOctave{tape: tape, frequency: octaves(5000),
		voices: [3]pitchVoice{newPitchVoice(&tape), newPitchVoice(&tape), newPitchVoice(&tape)}}
}

func (o *polyphonicOctave) Process(samples, knobs []float32, _ *Context) {
	rise := min(1000/(knobs[4]*Rate), 1)
	o.frequency += settle(0.0016, len(samples)) * (octaves(knobs[5]) - o.frequency)
	o.tone[0].Tune(hertz(o.frequency), 0.541)
	o.tone[1].Tune(hertz(o.frequency), 1.307)
	for i, in := range samples {
		o.tape.write(in)
		var output float32
		for v, ratio := range [3]float32{0.5, 2, 4} {
			if level := o.levels[v].Next(knobs[1+v] / [3]float32{100, 75, 70}[v]); level > 0.001 {
				output += level * o.voices[v].next(&o.tape, ratio)
			}
		}
		o.level = max(in, -in, 0.9998*o.level, 1e-6)
		if o.onsets != o.tape.onsets {
			o.onsets = o.tape.onsets
			o.slow = 0
		}
		o.slow = min(o.slow+rise*(o.level-o.slow), o.level)
		// strings that beat against each other are no new attack
		swell := min(1.2*o.slow/o.level, 1)
		o.swell += 0.02 * (swell*swell - o.swell)
		output, _, _ = o.tone[0].Process(o.swell * output)
		output, _, _ = o.tone[1].Process(output)
		samples[i] = o.dry.Next(knobs[0]/100)*in + output
	}
}
