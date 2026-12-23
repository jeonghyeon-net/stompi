package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "organ", Title: "Drawbar Organ", Group: "pitch",
		About: "Your chords on a tone wheel organ",
		New:   func() Block { return wide(newOrgan()) },
		Parameters: []Parameter{
			percentKnob("sub-octave", "Sub octave", 0, 60),
			percentKnob("fifth", "Fifth", 0, 35),
			percentKnob("unison", "Unison", 0, 70),
			percentKnob("octave", "Octave", 0, 50),
			percentKnob("twelfth", "Twelfth", 0, 35),
			percentKnob("top", "Top", 0, 35),
			percentKnob("percussion", "Percussion", 0, 60),
			percentKnob("chorus", "Chorus", 0, 60),
			percentKnob("drive", "Drive", 0, 35),
			percentKnob("dry", "Dry", 0, 0),
		}})
}

// organ plays each note of a chord on tone wheels, whose sines the drawbars mix, as
// loud for as long as the string sounds as it was struck. Percussion strikes the twelfth,
// which dies out in half a second; the chorus is the scanner of the old
// consoles, which runs along a line of 1 ms and back 7 times a second.
type organ struct {
	chord   chordVoices
	bars    [2]float32 // the sub octave and the fifth
	wheels  [8]float32 // the overtones from the unison on
	strokes strokes
	onsets  int
	strike  float32
	drive   float32
	struck  float32 // how loud the last stroke was
	fresh   int     // frames since then
	touch   float32
	tube    signal.SoftClip
	scanner signal.Oscillator
	line    *signal.Delay
	at      [2]slide
	mix     mixer
	dry     slide
	knobs   eased
}

func newOrgan() *organ {
	return &organ{chord: newChordVoices(), strokes: newStrokes(), tube: signal.SoftClip{Up: 1.3, Down: 0.8}, line: signal.NewDelay(Rate / 200)}
}

func (o *organ) sing(chord *chordVoices) (left, right float32) {
	o.strike *= 0.9998
	wheels := o.wheels
	wheels[2] += o.strike
	var sum float32
	for _, k := range chord.playing[:chord.count] {
		voice := &chord.voices[k]
		fifth := voice.under.times(voice.wave) // one and a half times the pitch
		sum += voice.gain * (o.bars[0]*voice.under.sine + o.bars[1]*fifth.sine + voice.sing(&wheels))
	}
	sum *= 1.9 * chord.lift
	// the louder a tube is driven, the more it flattens what is loud
	gain := 1.5 * signal.Exp2(5*o.drive)
	sum = o.tube.Process(gain*sum) * 0.05 / signal.Tanh(0.05*gain)
	if o.fresh++; o.fresh < chordRate/8 {
		o.struck = max(o.struck, chord.loud)
	}
	o.touch += 0.004 * (0.71*signal.Exp2(0.38*signal.Log2((o.struck+0.004)/0.05)) - o.touch)
	sum *= o.touch
	return sum, sum
}

// raised is the power of one and a half, by which a knob gets louder.
func raised(part float32) float32 { return part * float32(math.Sqrt(float64(part))) }

func (o *organ) ProcessStereo(left, right, knobs []float32, _ *Context) {
	touch := newChordTouch(6, 40, 0.75)
	for len(left) > 0 {
		count := min(len(left), span)
		smoothed := o.knobs.span(knobs)
		bar := func(at int, level float32) float32 { return level * raised(smoothed[at]/100) }
		unison, octave := smoothed[2]/100, smoothed[3]/100
		o.bars = [2]float32{bar(0, 2.2), bar(1, 2.6)}
		o.wheels = [8]float32{1.8 * unison * unison, 2.8 * octave * octave, bar(4, 2), bar(5, 1), bar(5, 0.5), bar(5, 0.6), 0, bar(5, 0.8)}
		o.drive = smoothed[8] / 100
		phase := o.scanner.Next(6.9 * float32(count))
		for s := range o.at {
			o.at[s].to(2+(0.001+0.0015*smoothed[7]/100)*Rate*(0.5+0.5*signal.Triangle(phase+0.25*float32(s))), count)
		}
		scanned := 0.45 * float32(math.Sqrt(float64(smoothed[7]/100)))
		behind := 1 - 0.3*smoothed[9]/100 // the guitar beside it
		o.mix.to(behind*(1-scanned), behind*scanned, count)
		o.dry.to(1.2*smoothed[9]/100, count)
		output := right[:count]
		for i, a := range left[:count] {
			b := output[i]
			in := 0.5 * (a + b)
			if o.strokes.next(in); o.onsets != o.strokes.onsets {
				o.fresh, o.struck = 0, 0.5*o.struck
				o.onsets, o.strike = o.strokes.onsets, 12*smoothed[6]*smoothed[6]/10000
			}
			y, _ := o.chord.next(in, &touch, o)
			o.line.Write(y)
			dry, mix := o.dry.next(), o.mix
			left[i] = dry*a + mix.next(y, o.line.Read(o.at[0].next()))
			output[i] = dry*b + o.mix.next(y, o.line.Read(o.at[1].next()))
		}
		left, right = left[count:], right[count:]
	}
}
