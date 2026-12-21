package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/dsp"
)

func init() {
	register(&Kind{Name: "wah", Title: "Wah", Group: "filter",
		New: func() Block { return newWah() },
		Params: []Param{
			switchKnob("mode", "Mode", 0, "envelope", "lfo", "pedal"),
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
	lfo                      lfo
	mode                     crossfade
	listen                   dsp.OnePole
	envelope                 dsp.Envelope
	attack, release          float32
	low, high, q, pedal, wet dsp.Smooth
	sensitivity              dsp.Smooth
	filter                   dsp.SVF
	hz                       float32 // where the filter is, for the tests
}

func newWah() *wah {
	w := &wah{lfo: newLFO(1), mode: newCrossfade(0), low: dsp.Smooth{Value: dsp.Log2(350)},
		high: dsp.Smooth{Value: dsp.Log2(2200)}, q: dsp.Smooth{Value: 5}, pedal: dsp.Smooth{Value: 0.5},
		wet: dsp.Smooth{Value: 1}, sensitivity: dsp.Smooth{Value: 1}}
	// the envelope hears little below 100 Hz, so that bass notes do not take it over
	w.listen.Tune(100)
	return w
}

// window is the range of levels, in octaves of amplitude, that the envelope
// sweeps over: 40 dB, up to full scale. The sensitivity starts at 6 dB, so
// that a guitar that peaks around -12 dBFS opens it most of the way.
const window = 40 / 6.0206

func (w *wah) Process(x, p []float32, c *Context) {
	w.mode.set(p[0])
	if p[5] != w.attack || p[6] != w.release {
		w.attack, w.release = p[5], p[6]
		w.envelope.Times(p[5]/1000, p[6]/1000)
	}
	hz := sweepTarget(p[7], p[8], c)
	sensitivity, low, high := dsp.DB(p[1]), dsp.Log2(p[2]), dsp.Log2(p[3])
	for i := range x {
		_, heard := w.listen.Process(x[i])
		level := w.envelope.Next(heard * w.sensitivity.Next(sensitivity))
		phase := w.lfo.next(hz)
		var at [2]float32
		for j, mode := range [...]int{w.mode.from, w.mode.to} {
			switch mode {
			case 0:
				at[j] = min(max(dsp.Log2(level)/window+1, 0), 1)
			case 1:
				at[j] = 0.5 + 0.5*dsp.Sine(phase)
			default:
				at[j] = w.pedal.Next(p[9] / 100)
			}
		}
		t := at[0] + w.mode.next()*(at[1]-at[0])
		l := w.low.Next(low)
		w.hz = dsp.Exp2(l + t*(w.high.Next(high)-l))
		q := w.q.Next(p[4])
		w.filter.Tune(w.hz, q)
		_, band, _ := w.filter.Process(x[i])
		// band/q peaks at 1; the square root of q keeps a wide band as loud as a narrow one
		y := band * float32(math.Sqrt(float64(q))) * (1 / q) * 1.6
		x[i] = blend(x[i], 2*dsp.Tanh(0.5*y), w.wet.Next(p[10]/100))
	}
}
