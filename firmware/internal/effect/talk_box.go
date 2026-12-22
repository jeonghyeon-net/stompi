package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "talk-box", Title: "Talking Filter", Group: "filter",
		About: "Says vowels as you play",
		New:   func() Block { return newTalkbox() },
		Params: append([]Param{
			switchKnob("from", "From", 4, "A", "E", "I", "O", "U"),
			switchKnob("to", "To", 1, "A", "E", "I", "O", "U"),
			percentKnob("morph", "Morph", 0, 15),
			{Name: "size", Title: "Voice", Unit: "%", Min: 60, Max: 170, Default: 100, Log: true},
			{Name: "focus", Title: "Focus", Min: 2, Max: 20, Default: 10, Log: true},
			{Name: "drive", Title: "Drive", Unit: "dB", Min: 0, Max: 40, Default: 20},
			percentKnob("mix", "Mix", 0, 100),
		}, motionKnobs(85, 250, 0, 2)...)})
}

// vowels are the first three resonances of the mouth for each vowel, in Hz,
// for a man's voice: Peterson and Barney, "Control methods used in a study
// of the vowels" (1952).
var vowels = [5][3]float32{{730, 1090, 2440}, {530, 1840, 2480}, {270, 2290, 3010}, {570, 840, 2410}, {300, 870, 2240}}

// formantLevels lift the upper resonances, where a guitar has less.
var formantLevels = [3]float32{1, 1.4, 1.2}

// talkbox sends a driven guitar through a mouth that moves from one vowel to
// another: as far as the morph knob says, with the playing, or with an LFO.
type talkbox struct {
	motion
	clip                         [2]signal.SoftClip
	mouth                        [2][3]signal.StateVariable
	from, to                     [3]signal.Smooth
	morph, size, q, in, out, wet signal.Smooth
}

func newTalkbox() *talkbox {
	t := &talkbox{motion: newMotion(), q: signal.Smooth{Value: 10}, in: signal.Smooth{Value: 10}, out: signal.Smooth{Value: makeup(10)}, wet: signal.Smooth{Value: 1}}
	for i := range t.from {
		t.from[i].Value, t.to[i].Value = signal.Log2(vowels[4][i]), signal.Log2(vowels[1][i])
	}
	t.clip = [2]signal.SoftClip{{Up: 1, Down: 0.7}, {Up: 1, Down: 0.7}}
	return t
}

func (t *talkbox) Process(x, p []float32, c *Context)          { t.play([][]float32{x}, p, c) }
func (t *talkbox) ProcessStereo(l, r, p []float32, c *Context) { t.play([][]float32{l, r}, p, c) }

func (t *talkbox) play(sides [][]float32, p []float32, c *Context) {
	rate := t.aim(p[7:], c)
	size, drive := signal.Log2(p[3]/100), signal.Gain(p[5])
	loud := makeup(drive)
	var from, to [3]float32
	for i := range from {
		from[i], to[i] = signal.Log2(vowels[choice(p[0], 5)][i]), signal.Log2(vowels[choice(p[1], 5)][i])
	}
	for i := range sides[0] {
		at := t.morph.Next(p[2]/100) + t.next(center(sides, i), p[7:], rate)
		at = min(max(at, 0), 1)
		voice, q := t.size.Next(size), t.q.Next(p[4])
		in, wet := t.in.Next(drive), t.wet.Next(p[6]/100)
		var driven [2]float32
		for s, x := range sides {
			driven[s] = t.clip[s].Process(in * x[i])
		}
		var sum [2]float32
		for f := range formantLevels {
			a := t.from[f].Next(from[f])
			hz := signal.Exp2(a + at*(t.to[f].Next(to[f])-a) + voice)
			t.mouth[0][f].Tune(hz, q)
			t.mouth[1][f].Follow(&t.mouth[0][f])
			for s := range sides {
				_, band, _ := t.mouth[s][f].Process(driven[s])
				sum[s] += formantLevels[f] * band
			}
		}
		// the band has a gain of q at its middle
		level := 1.15 / (2 + 0.4*q) * t.out.Next(loud)
		for s, x := range sides {
			x[i] = blend(x[i], level*sum[s], wet)
		}
	}
}
