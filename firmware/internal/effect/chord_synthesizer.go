package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "chord-synthesizer", Title: "Chord Synthesizer", Group: "pitch",
		About: "Whole chords on a warm, wide analog synthesizer",
		New:   func() Block { return wide(newChordSynthesizer()) },
		Parameters: []Parameter{
			switchKnob("wave", "Wave", 0, "saw", "square", "octaves"),
			percentKnob("sub-octave", "Sub octave", 0, 50),
			frequencyKnob("cutoff", "Cutoff", 160, 6000, 500),
			percentKnob("resonance", "Resonance", 0, 30),
			percentKnob("sweep", "Filter sweep", 0, 45),
			timeKnob("decay", "Sweep decay", 30, 4000, 600),
			timeKnob("attack", "Attack", 5, 3000, 30),
			timeKnob("release", "Release", 20, 6000, 350),
			percentKnob("width", "Width", 0, 60),
			percentKnob("dry", "Dry", 0, 0),
		}})
}

// chordSynthesizer plays the notes of a chord as the first synthesizers with a voice
// for each key did: a wave of an oscillator, a sub octave, a filter that every new
// note opens and that falls shut again, and a chorus which makes them wide.
type chordSynthesizer struct {
	chord            chordVoices
	wave             crossfade
	sub, sweep, fall float32
	cutoff           float32 // log2
	resonance, open  float32
	level            float32 // which makes up for the resonance
	filter           signal.StateVariable
	strokes          strokes
	onsets           int
	line             *signal.Delay
	oscillator       signal.Oscillator
	at               [2]slide
	dry, width       slide
	knobs            eased
}

func newChordSynthesizer() *chordSynthesizer {
	return &chordSynthesizer{chord: newChordVoices(), strokes: newStrokes(), wave: newCrossfade(0), line: signal.NewDelay(Rate / 50)}
}

// play is a wave of a voice.
func (v *chordVoice) play(wave int) float32 {
	part := v.part
	y := v.wave.buzz(part)
	switch above := v.wave.times(v.wave).buzz(part * part); wave {
	case 1:
		return 1.2 * (y - part*above) // the overtones with odd numbers
	case 2:
		return 0.4*y + 1.2*above
	}
	return y
}

func (c *chordSynthesizer) sing(chord *chordVoices) (left, right float32) {
	c.open -= c.fall * c.open
	if chord.tick == 0 {
		c.filter.Tune(2*min(signal.Exp2(c.cutoff+5*c.sweep*c.open), 9000), c.resonance)
	}
	part := c.wave.next()
	var sum float32
	for _, k := range chord.playing[:chord.count] {
		voice := &chord.voices[k]
		if chord.tick == 0 || voice.age < 2 {
			voice.part = buzzing(voice.frequency, 5500)
		}
		y := voice.play(c.wave.to)
		if part < 1 {
			y = blend(voice.play(c.wave.from), y, part)
		}
		sum += voice.gain * (y + c.sub*voice.under.buzz(0.6))
	}
	low, _, _ := c.filter.Process(sum * chord.lift)
	low = 0.46 * c.level * signal.Tanh(2*low)
	return low, low
}

func (c *chordSynthesizer) ProcessStereo(left, right, knobs []float32, _ *Context) {
	touch := newChordTouch(knobs[6], knobs[7], 0.4)
	c.wave.set(knobs[0])
	c.fall = 1000 / (knobs[5] * chordRate)
	for len(left) > 0 {
		count := min(len(left), span)
		smoothed := c.knobs.span(knobs)
		c.sub, c.cutoff = 1.6*smoothed[1]/100, signal.Log2(smoothed[2])
		resonance := smoothed[3] / 100
		c.resonance, c.sweep, c.level = 0.6+7*raised(resonance), smoothed[4]/100, signal.Exp2(0.36-1.2*resonance)
		phase := c.oscillator.Next(0.6 * float32(count))
		for s := range c.at {
			c.at[s].to(0.0035*Rate+0.0017*Rate*signal.Triangle(phase+0.5*float32(s)), count)
		}
		c.dry.to(smoothed[9]/100, count)
		c.width.to(smoothed[8]/100, count)
		output := right[:count]
		for i, a := range left[:count] {
			b := output[i]
			in := 0.5 * (a + b)
			if c.strokes.next(in); c.onsets != c.strokes.onsets {
				c.onsets, c.open = c.strokes.onsets, 1
			}
			y, _ := c.chord.next(in, &touch, c)
			c.line.Write(y)
			dry, width := c.dry.next(), c.width.next()
			y *= 1 - 0.7*width
			left[i] = dry*a + y + width*c.line.Read(c.at[0].next())
			output[i] = dry*b + y + width*c.line.Read(c.at[1].next())
		}
		left, right = left[count:], right[count:]
	}
}
