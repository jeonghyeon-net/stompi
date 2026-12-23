package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "chord-synthesizer", Title: "Chord Synthesizer", Group: "pitch",
		About: "Whole chords on a warm, wide analog synthesizer",
		New:   func() Block { return wide(newChordSynthesizer()) },
		Parameters: []Parameter{
			switchKnob("wave", "Wave", 0, "saw", "square", "octaves"),
			percentKnob("sub-octave", "Sub octave", 0, 50),
			frequencyKnob("cutoff", "Cutoff", 160, 6000, 650),
			percentKnob("resonance", "Resonance", 0, 40),
			percentKnob("sweep", "Filter sweep", 0, 60),
			timeKnob("decay", "Sweep decay", 30, 4000, 600),
			timeKnob("attack", "Attack", 5, 3000, 20),
			timeKnob("release", "Release", 20, 12000, 500),
			percentKnob("width", "Width", 0, 55),
			percentKnob("dry", "Dry", 0, 0),
		}})
}

// chordSynthesizer plays the notes of a chord as the first synthesizers with a voice
// for each key did: a wave of an oscillator, a sub octave, a filter that every new
// note opens and that falls shut again, and a chorus which makes them wide,
// deeper and quicker the wider they are.
type chordSynthesizer struct {
	chord            chordVoices
	wave             crossfade
	sub, sweep, fall float32
	cutoff           float32 // log2
	resonance, open  float32
	full             float32 // which makes up for the sub octave
	level            float32 // which makes up for the resonance
	filter           signal.StateVariable
	strokes          strokes
	breath           breath
	onsets           int
	line             *signal.Delay
	oscillator       signal.Oscillator
	at               [4]slide
	slow, quick      signal.Oscillator
	low              signal.OnePole // stays in the middle: a copy so late would cancel it
	under, air       signal.OnePole
	dry, width       slide
	whole            slide
	knobs            eased
}

func newChordSynthesizer() *chordSynthesizer {
	synthesizer := &chordSynthesizer{chord: newChordVoices(), strokes: newStrokes(), wave: newCrossfade(0), line: signal.NewDelay(Rate / 50)}
	synthesizer.low.Tune(270)
	synthesizer.under.Tune(270)
	synthesizer.air.Tune(1800)
	return synthesizer
}

// play is a wave of a voice.
func (v *chordVoice) play(wave int) float32 {
	part, octave := v.part, v.wave.times(v.wave)
	y, above := v.wave.buzz(part), octave.buzz(part*part)
	switch wave {
	case 1:
		return 1.4 * (y - part*above) // the overtones with odd numbers
	case 2:
		return 0.95*above + 0.8*octave.times(octave).buzz(part*part*part*part)
	}
	return y
}

// depths is how much sub octave each wave has.
var depths = [3]float32{1, 0.1, 1}

func (c *chordSynthesizer) sing(chord *chordVoices) (left, right float32) {
	c.open -= c.fall * c.open
	if chord.tick == 0 {
		c.filter.Tune(2*min(signal.Exp2(c.cutoff+5*c.sweep*c.open), 9000), c.resonance)
	}
	part := c.wave.next()
	// a sub octave would fill the holes of a square
	sub := c.sub * blend(depths[c.wave.from], depths[c.wave.to], part)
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
		sum += voice.gain * (y + sub*voice.under.buzz(0.6))
	}
	low, _, _ := c.filter.Process(c.full * sum * chord.lift)
	low = 0.33 * c.level * signal.Tanh(2*low)
	return low, low
}

func (c *chordSynthesizer) ProcessStereo(left, right, knobs []float32, _ *Context) {
	touch := newChordTouch(knobs[6], knobs[7], 0.4)
	c.wave.set(knobs[0])
	c.fall = 1000 / (knobs[5] * chordRate)
	for len(left) > 0 {
		count := min(len(left), span)
		smoothed := c.knobs.span(knobs)
		c.sub, c.cutoff = 4*raised(smoothed[1]/100), signal.Log2(smoothed[2])
		c.full = 1.05 / float32(math.Sqrt(float64(1+0.08*c.sub*c.sub)))
		resonance := smoothed[3] / 100
		c.resonance, c.sweep, c.level = 0.6+7*raised(resonance), smoothed[4]/100, signal.Exp2(0.36-1.2*resonance)
		width := smoothed[8] / 100
		phase := c.oscillator.Next((0.3 + 0.6*width) * float32(count))
		slow := c.slow.Next(0.37 * float32(count))
		quick, deep := c.quick.Next(5.6*float32(count)), 0.0008*Rate*width*width
		for s := range 2 {
			side := 0.5 * float32(s)
			c.at[s].to(0.003*Rate+0.0024*Rate*signal.Sine(phase+side)+deep*signal.Sine(quick+side), count)
			c.at[2+s].to(0.0075*Rate+0.004*Rate*signal.Sine(slow+side)-deep*signal.Sine(quick+side+0.3), count)
		}
		c.dry.to(1.2*smoothed[9]/100, count)
		behind := 1 - 0.3*smoothed[9]/100 // the guitar beside it
		c.width.to(width, count)
		// as loud at every width
		alone := 1 - 0.85*width
		c.whole.to(1/float32(math.Sqrt(float64(alone*alone+2*width*width*(1+1.9*width)))), count)
		output := right[:count]
		for i, a := range left[:count] {
			b := output[i]
			in := 0.5 * (a + b)
			if c.strokes.next(in); c.onsets != c.strokes.onsets {
				c.onsets, c.open = c.strokes.onsets, 1
			}
			y, _ := c.chord.next(in, &touch, c)
			y *= behind * c.breath.next(c.strokes.onsets, knobs[6])
			dry, width := c.dry.next(), c.width.next()
			low, y := c.low.Process(y)
			// the wider, the brighter
			_, air := c.air.Process(y)
			y += 2.8 * width * air
			_, high := c.under.Process(y)
			c.line.Write(high)
			wide := c.whole.next()
			y = low + wide*y*(1-0.85*width)
			width *= wide
			left[i] = dry*a + y + width*(c.line.Read(c.at[0].next())+c.line.Read(c.at[2].next()))
			output[i] = dry*b + y + width*(c.line.Read(c.at[1].next())+c.line.Read(c.at[3].next()))
		}
		left, right = left[count:], right[count:]
	}
}
