package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "twelve", Title: "Twelve Strings", Group: "pitch",
		About: "Turns six strings into twelve",
		New:   newTwelve, Params: []Param{
			percentKnob("octave", "Octave strings", 0, 70),
			percentKnob("unison", "Unison strings", 0, 60),
			{Name: "detune", Title: "Detune", Unit: "cents", Max: 60, Default: 10},
			{Name: "spread", Title: "Spread", Unit: "ms", Min: 1, Max: 50, Default: 9, Log: true},
			percentKnob("bright", "Bright", 0, 50),
		}})
}

// twelve adds the second string of each course of a guitar with twelve: an
// octave up on the low strings, in unison on the high ones, all a little out
// of tune and hit a moment later.
type twelve struct {
	low, high      pitchTape
	octave, unison pitchHead
	split          signal.StateVariable
	cut            signal.OnePole
	line           *signal.Delay
	late           float32
	up, same       signal.Smooth
	cents, edge    signal.Smooth
	drift          drift
}

func newTwelve() Block {
	t := &twelve{low: newPitchTape(), high: newPitchTape(), line: signal.NewDelay(Rate * 50 / 1000), late: Rate * 9 / 1000, drift: drift{seed: 7}}
	t.split.Tune(420, 0.6)
	t.cut.Tune(1500)
	t.low.tune(2)
	return t
}

func (t *twelve) Process(x, p []float32, _ *Context) {
	for i, in := range x {
		cents := t.cents.Next(p[2]) * (1 + 0.3*t.drift.next())
		low, _, high := t.split.Process(in)
		t.low.write(low)
		t.high.write(high)
		y := 3*t.up.Next(p[0]/100)*t.octave.next(&t.low, ratio(12+cents/100)) +
			2*t.same.Next(p[1]/100)*t.unison.next(&t.high, ratio(cents/100))
		_, edge := t.cut.Process(y)
		t.line.Write(y + (t.edge.Next(p[4]/25)-1)*edge)
		t.late += 0.0005 * (p[3]*Rate/1000 - t.late)
		x[i] = in + t.line.Read(t.late)
	}
}
