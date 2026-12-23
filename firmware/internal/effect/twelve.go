package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "twelve", Title: "Twelve Strings", Group: "pitch",
		About: "Turns six strings into twelve",
		New:   newTwelve, Parameters: []Parameter{
			percentKnob("octave", "Octave strings", 0, 65),
			percentKnob("unison", "Unison strings", 0, 45),
			{Name: "detune", Title: "Detune", Unit: "cents", Max: 100, Default: 14},
			{Name: "spread", Title: "Spread", Unit: "ms", Min: 1, Max: 160, Default: 14, Log: true},
			percentKnob("bright", "Bright", 0, 65),
		}})
}

// twelve adds the second string of each course of a guitar with twelve: an
// octave up on the low strings, in unison on the high ones, all a little out
// of tune and hit a moment later.
type twelve struct {
	low, high   pitchTape
	octave      pitchVoice
	unison      pitchHead
	split       signal.StateVariable
	cut, body   signal.OnePole
	loud        signal.Envelope
	line        *signal.Delay
	late        float32
	up, same    signal.Smooth
	cents, edge signal.Smooth
	drift       drift
}

func newTwelve() Block {
	low := newChordTape()
	twelve := &twelve{low: low, octave: newPitchVoice(&low), high: newPitchTape(), line: signal.NewDelay(Rate * 160 / 1000), late: Rate * 14 / 1000, drift: drift{seed: 7}}
	twelve.split.Tune(350, 0.6)
	twelve.cut.Tune(1800)
	twelve.body.Tune(200)
	twelve.loud.Times(0.004, 0.15)
	twelve.low.tune(2)
	return twelve
}

func (t *twelve) Process(samples, knobs []float32, _ *Context) {
	for i, in := range samples {
		cents := t.cents.Next(knobs[2]) * (1 + 0.3*t.drift.next())
		low, _, high := t.split.Process(in)
		t.low.write(low)
		t.high.write(high)
		y := 2.4*t.up.Next(knobs[0]/100)*t.octave.next(&t.low, ratio(12+cents/100)) +
			2.7*t.same.Next(knobs[1]/100)*t.unison.next(&t.high, ratio(cents/100))
		t.line.Write(y)
		t.late += min(max(0.0005*(knobs[3]*Rate/1000-t.late), -0.5), 0.5)
		y = 0.6*in + t.line.Read(t.late)
		// thin and bright, and squeezed until it chimes, but not the hiss
		_, edge := t.cut.Process(y)
		body, _ := t.body.Process(y)
		y += (t.edge.Next(knobs[4]/25)-1)*edge - 0.6*body
		loud := t.loud.Next(y)
		squeeze := signal.Exp2(-0.42*signal.Log2(max(loud, 0.012)/0.05)) * min(loud/0.02, 1)
		samples[i] = 1.1 * squeeze * y
	}
}
