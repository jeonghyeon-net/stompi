package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "harmony", Title: "Harmony", Group: "pitch",
		About: "Two lead guitars sing along in your key",
		New:   newHarmony, Parameters: []Parameter{
			switchKnob("key", "Key", 0, "C", "C♯", "D", "E♭", "E", "F", "F♯", "G", "A♭", "A", "B♭", "B"),
			switchKnob("scale", "Scale", 0, "major", "minor", "harmonic minor", "dorian", "mixolydian", "pentatonic", "blues"),
			switchKnob("voice1", "First voice", 9, voicings...),
			percentKnob("level1", "First level", 0, 75),
			switchKnob("voice2", "Second voice", 11, voicings...),
			percentKnob("level2", "Second level", 0, 60),
			percentKnob("dry", "Dry", 0, 42),
		}})
}

var voicings = []string{"octave down", "7th down", "6th down", "5th down", "4th down", "3rd down", "2nd down",
	"unison", "2nd up", "3rd up", "4th up", "5th up", "6th up", "7th up", "octave up", "key note"}

// keyNote is the last of them, less the seven down: the key itself, below
// every note, as a drone.
const keyNote = 15 - 7

// scaleSteps are the semitones of each step above the key. The scales of
// five and six notes repeat some, so that a third is always two steps.
var scaleSteps = [...][7]int{
	{0, 2, 4, 5, 7, 9, 11},
	{0, 2, 3, 5, 7, 8, 10},
	{0, 2, 3, 5, 7, 8, 11},
	{0, 2, 3, 5, 7, 9, 10},
	{0, 2, 4, 5, 7, 9, 10},
	{0, 2, 4, 4, 7, 9, 12},
	{0, 3, 3, 5, 6, 7, 10},
}

// harmony plays along with single notes, in two voices that keep to a scale:
// each is as many steps from the note as it is told, so that a third is major
// or minor as the scale has it. The voices follow bends and vibrato, and sound like two
// guitars that play a solo.
type harmony struct {
	tape      pitchTape
	voices    [2]pitchVoice
	melody    melody
	heard     float32 // the note, in Hz
	note      int     // and by its number in MIDI
	semitones [2]float32
	level     [2]signal.Smooth
	dry       signal.Smooth
	loud      signal.Envelope
	lead      signal.StateVariable
}

func newHarmony() Block {
	tape := newChordTape()
	harmony := &harmony{tape: tape, voices: [2]pitchVoice{newPitchVoice(&tape), newPitchVoice(&tape)}, melody: newMelody(), note: 60}
	harmony.loud.Times(0.003, 0.15)
	harmony.lead.Tune(1100, 0.8)
	return harmony
}

// harmonize returns how many semitones a voice is from a note: always on the
// scale, even when the note is not.
func harmonize(note, key int, scale *[7]int, steps int) float32 {
	from := (note - key + 120) % 12
	if steps == keyNote {
		return float32(-from)
	}
	nearest, off := 0, 12
	for i, s := range scale {
		if d := max(s-from, from-s); d < off {
			nearest, off = i, d
		}
	}
	to := nearest + steps + 7
	return float32(scale[to%7] + 12*(to/7-1) - from)
}

func (h *harmony) Process(samples, knobs []float32, _ *Context) {
	key, scale := int(knobs[0]+0.5), &scaleSteps[int(knobs[1]+0.5)]
	var target [2]float32
	for v := range target {
		target[v] = harmonize(h.note, key, scale, int(knobs[2+2*v]+0.5)-7)
	}
	h.tape.tune(ratio(max(target[0], target[1])))
	for i, in := range samples {
		h.tape.write(in)
		if h.melody.next(in, h.tape.onsets); h.melody.note != h.heard {
			h.heard = h.melody.note
			// a bend has to come well into the next note to change the voices
			n := 69 + 12*signal.Log2(h.heard/440)
			if off := n - float32(h.note); max(off, -off) > 0.65 {
				h.note = int(n + 0.5)
				for v := range target {
					target[v] = harmonize(h.note, key, scale, int(knobs[2+2*v]+0.5)-7)
				}
			}
		}
		var output float32
		for v := range h.voices {
			h.semitones[v] += 0.004 * (target[v] - h.semitones[v])
			output += h.level[v].Next(1.4*raised(knobs[3+2*v]/100)) * h.voices[v].next(&h.tape, ratio(h.semitones[v]))
		}
		// a lead guitar pushes what is around 1 kHz, and holds a note that fades, but no hiss
		_, band, _ := h.lead.Process(output)
		loud := h.loud.Next(in)
		hold := float32(math.Sqrt(float64(0.05/max(loud, 0.005)))) * min(loud/0.003, 1)
		samples[i] = h.dry.Next(knobs[6]/85)*in + 1.6*hold*(0.5*output+0.9*band)
	}
}
