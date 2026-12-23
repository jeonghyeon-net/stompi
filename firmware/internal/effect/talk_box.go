package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "talk-box", Title: "Talking Filter", Group: "filter",
		About: "Says vowels as you play",
		New:   func() Block { return newTalkBox() },
		Parameters: append([]Parameter{
			switchKnob("from", "From", 4, "A", "E", "I", "O", "U"),
			switchKnob("to", "To", 1, "A", "E", "I", "O", "U"),
			percentKnob("morph", "Morph", 0, 0),
			{Name: "size", Title: "Voice", Unit: "%", Min: 60, Max: 170, Default: 100, Log: true},
			{Name: "focus", Title: "Focus", Min: 2, Max: 20, Default: 13, Log: true},
			{Name: "drive", Title: "Drive", Unit: "dB", Min: 0, Max: 46, Default: 24},
			percentKnob("mix", "Mix", 0, 100),
		}, motionKnobs(100, 80, 300, 0, 2)...)})
}

// vowels are the first resonances of the mouth for each vowel, in Hz, for a
// man's voice: Peterson and Barney, "Control methods used in a study of the
// vowels" (1952). The fourth hardly moves.
var vowels = [5][4]float32{{730, 1090, 2440, 3400}, {530, 1840, 2480, 3500}, {270, 2290, 3010, 3600}, {570, 840, 2410, 3300}, {300, 870, 2240, 3200}}

// vowelPeaks are how loud the resonances of each vowel are, the upper ones lifted, as a guitar
// has less there: lips that close, as for O and U, keep them in.
var vowelPeaks = [5][4]float32{{1, 2.8, 1.2, 0.8}, {1, 2.6, 2.4, 1.6}, {0.9, 3.4, 3.4, 2.4}, {1.3, 1.8, 0.4, 0.2}, {1.4, 1, 0.3, 0.2}}

// talkBox sends a driven guitar through a mouth that moves from one vowel to
// another: as far as the morph knob says, with the playing, or with a slow
// oscillator.
type talkBox struct {
	motion
	clip                          [2]signal.SoftClip
	bright                        [2]signal.OnePole
	mouth                         [2][4]signal.StateVariable
	from, to, closed, open        [4]signal.Smooth // where the resonances are, and how loud
	morph, size, quality, in, wet signal.Smooth
}

// works says that nothing moves from a vowel to the same one.
func (*talkBox) works(knob int, _ bool, knobs func(int) float32) bool {
	return knob != 2 && knob < 7 || choice(knobs(0), len(vowels)) != choice(knobs(1), len(vowels))
}

func newTalkBox() *talkBox {
	talkBox := &talkBox{motion: newMotion(), quality: signal.Smooth{Value: 13}, in: signal.Smooth{Value: 24}, wet: signal.Smooth{Value: 1}}
	for i := range talkBox.from {
		talkBox.from[i].Value, talkBox.to[i].Value = signal.Log2(vowels[4][i]), signal.Log2(vowels[1][i])
		talkBox.closed[i].Value, talkBox.open[i].Value = vowelPeaks[4][i], vowelPeaks[1][i]
	}
	for i := range talkBox.bright {
		talkBox.bright[i].Tune(900)
	}
	talkBox.clip = [2]signal.SoftClip{{Up: 1, Down: 0.7}, {Up: 1, Down: 0.7}}
	talkBox.rest = 0.2
	return talkBox
}

func (t *talkBox) Process(samples, knobs []float32, context *Context) {
	t.play([][]float32{samples}, knobs, context)
}
func (t *talkBox) ProcessStereo(left, right, knobs []float32, context *Context) {
	t.play([][]float32{left, right}, knobs, context)
}

func (t *talkBox) play(sides [][]float32, knobs []float32, context *Context) {
	rate := t.aim(knobs[7:], context)
	size, drive := signal.Log2(knobs[3]/100), knobs[5]
	first, last := choice(knobs[0], 5), choice(knobs[1], 5)
	var from, to [4]float32
	for i := range from {
		from[i], to[i] = signal.Log2(vowels[first][i]), signal.Log2(vowels[last][i])
	}
	var loud [4]float32
	for i := range sides[0] {
		heard := center(sides, i)
		moved, morph := t.next(heard, knobs[7:], rate)+0.5*t.wave, t.morph.Next(knobs[2]/100)
		// room for the oscillator, which would turn at an end twice as often
		sway := 0.25 * t.depth.Value
		morph = min(max(morph, sway), 1-sway)
		// an envelope that goes back starts from the other vowel, and past an end it turns
		at := morph + max(-t.amount.Value, 0)*(1-2*morph) + moved
		at = min(max(at, -at), 2)
		at = min(at, 2-at)
		voice, quality := t.size.Next(size), t.quality.Next(knobs[4])
		in, wet := signal.Gain(t.in.Next(drive)), t.wet.Next(knobs[6]/100)
		var driven [2]float32
		for s, samples := range sides {
			// a guitar is darker than a voice
			_, high := t.bright[s].Process(samples[i])
			driven[s] = t.clip[s].Process(in * (samples[i] + 2*high))
		}
		var sum [2]float32
		for f := range from {
			if i%2 == 0 { // often enough
				a := t.from[f].Next(from[f])
				t.mouth[0][f].Tune(signal.Exp2(a+at*(t.to[f].Next(to[f])-a)+voice), quality)
				t.mouth[1][f].Follow(&t.mouth[0][f])
				a = t.closed[f].Next(vowelPeaks[first][f])
				loud[f] = a + at*(t.open[f].Next(vowelPeaks[last][f])-a)
			}
			for s := range sides {
				low, band, _ := t.mouth[s][f].Process(driven[s])
				sum[s] += loud[f] * band
				if f == 0 { // the chest sounds below the mouth
					sum[s] += 3.5 * low
				}
			}
		}
		// the band is as loud at its middle as its quality is high
		level := 0.38 / (2 + 0.4*quality) * restored(in, t.loud.next(heard))
		for s, samples := range sides {
			samples[i] = blend(samples[i], level*sum[s], wet)
		}
	}
}
