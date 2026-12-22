package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "comb", Title: "Chord Resonator", Group: "filter",
		About: "Strings that ring along in a chord you choose",
		New:   func() Block { return wide(newComb()) },
		Parameters: []Parameter{
			noteParameter,
			switchKnob("octave", "Octave", 1, "low", "middle", "high"),
			switchKnob("chord", "Chord", 3, "unison", "octaves", "fifths", "major", "minor", "fourths"),
			switchKnob("shape", "Shape", 0, "full", "hollow"),
			{Name: "decay", Title: "Decay", Unit: "s", Min: 0.1, Max: 10, Default: 2, Log: true},
			frequencyKnob("damping", "Damping", 1200, 16000, 6000),
			percentKnob("mix", "Mix", 0, 75),
		}})
}

// chords are the half steps of the four strings above the note.
var chords = [6][4]float32{{0, 0.08, -0.08, 0}, {-12, 0, 12, 24}, {-12, 0, 7, 19}, {0, 4, 7, 16}, {0, 3, 7, 15}, {0, 5, 10, 15}}

// comb plays the guitar into four tuned pipes of metal, which hum a chord
// whatever is played: comb filters whose feedback goes through a low pass.
// Hollow turns the feedback over, which leaves the odd harmonics only, as in
// a pipe closed at one end.
type comb struct {
	strings [4]resonator
	low     signal.OnePole
	wet, in signal.Smooth
	retune  retune
	sign    float32
}

func newComb() *comb {
	comb := &comb{wet: signal.Smooth{Value: 0.75}}
	comb.low.Tune(60)
	for i := range comb.strings {
		comb.strings[i] = newResonator()
	}
	return comb
}

func (b *comb) aim(knobs []float32) {
	for i := range b.strings {
		b.strings[i].aim(knobs[4], knobs[5])
	}
}

// tune tunes the strings to one of all the settings of the four switches.
func (b *comb) tune(now int) {
	root := c2 + 1 + float32(now%12)/12 + float32(now/12%3)
	b.sign = 1
	if now/36/6 > 0 {
		// half as long for the same note, since it takes two ways to come back
		// upright
		b.sign = -1
		root++
	}
	for i, up := range chords[now/36%6] {
		b.strings[i].tune(root + up/12)
	}
}

func (b *comb) ProcessStereo(left, right, knobs []float32, _ *Context) {
	want := choice(knobs[0], 12) + 12*(choice(knobs[1], 3)+3*(choice(knobs[2], 6)+6*choice(knobs[3], 2)))
	b.aim(knobs)
	// the longer it rings the more gathers up
	in := 0.6 * float32(math.Sqrt(float64(1-b.strings[0].want)))
	for i := range left {
		now, level, changed := b.retune.next(want)
		if changed {
			b.tune(now)
			b.aim(knobs)
		}
		_, x := b.low.Process(0.5 * (left[i] + right[i]) * b.in.Next(in))
		var out [2]float32
		for j := range b.strings {
			out[j&1] += b.strings[j].next(x, b.sign)
		}
		a, z := out[0]+0.3*out[1], out[1]+0.3*out[0]
		wet := b.wet.Next(knobs[6] / 100)
		left[i] = blend(left[i], 2*level*signal.Tanh(a), wet)
		right[i] = blend(right[i], 2*level*signal.Tanh(z), wet)
	}
}
