package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "wah", Title: "Wah", Group: "filter",
		About: "By a pedal, by your picking or by itself",
		New:   func() Block { return newWah() },
		Params: []Param{
			switchKnob("mode", "Mode", 0, "envelope", "oscillator", "pedal"),
			{Name: "sensitivity", Title: "Sensitivity", Unit: "dB", Min: -24, Max: 24, Default: 6},
			{Name: "low", Title: "Low", Unit: "Hz", Min: 80, Max: 1000, Default: 350, Log: true},
			{Name: "high", Title: "High", Unit: "Hz", Min: 500, Max: 5000, Default: 2200, Log: true},
			{Name: "resonance", Title: "Resonance", Min: 0.7, Max: 15, Default: 5, Log: true},
			{Name: "attack", Title: "Attack", Unit: "ms", Min: 1, Max: 50, Default: 5, Log: true},
			{Name: "release", Title: "Release", Unit: "ms", Min: 20, Max: 1000, Default: 150, Log: true},
			sweepRate(0.05, 10, 1),
			sweepSync,
			percentKnob("pedal", "Pedal", 0, 50),
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// wah sweeps a resonant band pass between the low and the high frequency:
// with the level of the playing (an envelope filter), with an LFO, or held
// where the pedal knob puts it. The filter is the state variable filter of
// V. Zavalishin, "The Art of VA Filter Design", tuned anew for every frame.
// Each mode makes a position from 0 to 1; a switch of mode crossfades the
// positions, so the filter glides and does not click.
type wah struct {
	follower
	lfo                      lfo
	mode                     crossfade
	low, high, q, pedal, wet signal.Smooth
	sensitivity              signal.Smooth
	filter                   [2]signal.StateVariable
	hz                       float32 // where the filter is, for the tests
}

func newWah() *wah {
	return &wah{follower: newFollower(), lfo: newLFO(1), mode: newCrossfade(0), low: signal.Smooth{Value: signal.Log2(350)},
		high: signal.Smooth{Value: signal.Log2(2200)}, q: signal.Smooth{Value: 5}, pedal: signal.Smooth{Value: 0.5},
		wet: signal.Smooth{Value: 1}, sensitivity: signal.Smooth{Value: 1}}
}

func (w *wah) Process(x, p []float32, c *Context)          { w.play([][]float32{x}, p, c) }
func (w *wah) ProcessStereo(l, r, p []float32, c *Context) { w.play([][]float32{l, r}, p, c) }

func (w *wah) play(sides [][]float32, p []float32, c *Context) {
	w.mode.set(p[0])
	w.times(p[5], p[6])
	hz := sweepTarget(p[7], p[8], c)
	sensitivity, low, high := signal.Gain(p[1]), signal.Log2(p[2]), signal.Log2(p[3])
	for i := range sides[0] {
		level := w.next(center(sides, i) * w.sensitivity.Next(sensitivity))
		phase := w.lfo.next(hz)
		pedal := w.pedal.Next(p[9] / 100)
		var at [2]float32
		for j, mode := range [...]int{w.mode.from, w.mode.to} {
			switch mode {
			case 0:
				at[j] = opened(level)
			case 1:
				at[j] = 0.5 + 0.5*signal.Sine(phase)
			default:
				at[j] = pedal
			}
		}
		t := at[0] + w.mode.next()*(at[1]-at[0])
		l := w.low.Next(low)
		w.hz = signal.Exp2(l + t*(w.high.Next(high)-l))
		q := w.q.Next(p[4])
		// band/q peaks at 1; the square root of q keeps a wide band as loud as a narrow one
		gain := 1.6 / float32(math.Sqrt(float64(q)))
		wet := w.wet.Next(p[10] / 100)
		for s, x := range sides {
			w.filter[s].Tune(w.hz, q)
			_, band, _ := w.filter[s].Process(x[i])
			x[i] = blend(x[i], 2*signal.Tanh(0.5*gain*band), wet)
		}
	}
}
