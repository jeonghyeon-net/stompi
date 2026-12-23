package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "widener", Title: "Stereo Widener", Group: "utility",
		About: "A second player beside you: wide, and the lows stay centred",
		New:   func() Block { return wide(&widener{line: signal.NewDelay(Rate / 20)}) },
		Parameters: []Parameter{
			percentKnob("width", "Width", 0, 90),
			{Name: "spread", Title: "Spread", Unit: "ms", Min: 0.5, Max: 35, Default: 18, Log: true},
			{Name: "lows", Title: "Mono below", Unit: "Hz", Min: 20, Max: 3000, Default: 120, Log: true},
		}})
}

// widener makes a wide sound of a mono one: a late copy, its phase stirred by
// all-passes, goes to the left as it is and to the right upside down. It wanders a little, as a
// second player does. Added up
// to mono the two cancel and only the sound that came in is left. The lows
// stay in the middle.
type widener struct {
	line      *signal.Delay
	stir      [4]signal.Allpass
	cut       signal.StateVariable
	frequency glide
	spread    float32 // log2 ms
	sway      signal.Oscillator
	moved     float32 // ms
	width     ease
}

// stirs are where the all-passes turn the phase, in Hz.
var stirs = [4]float32{signal.AllpassGain(250), signal.AllpassGain(800), signal.AllpassGain(2200), signal.AllpassGain(6000)}

func (w *widener) ProcessStereo(left, right, knobs []float32, _ *Context) {
	sway := 1.2 * min(knobs[1]/10, 1) * signal.Sine(w.sway.Next(0.4*float32(len(left))))
	width := 1.6 * signal.Exp2(1.3*signal.Log2(max(knobs[0]/100, 1e-6)))
	first := w.frequency.aim(knobs[2])
	spread := signal.Log2(knobs[1])
	if first {
		w.spread = spread
	}
	for i := range left {
		if w.frequency.next() || first {
			first = false
			w.cut.Tune(w.frequency.frequency(), math.Sqrt2/2)
		}
		middle, side := 0.5*(left[i]+right[i]), 0.5*(left[i]-right[i])
		w.line.Write(middle)
		w.spread += 0.001 * (spread - w.spread)
		w.moved += 0.001 * (sway - w.moved)
		late := w.line.Read((signal.Exp2(w.spread) + w.moved) * (Rate / 1000))
		for n := range w.stir {
			late = w.stir[n].Process(late, stirs[n])
		}
		width := w.width.next(width)
		_, _, side = w.cut.Process(side + width*late)
		// as loud as it came in
		g := 1 / (1 + 0.25*width*width)
		left[i], right[i] = g*(middle+side), g*(middle-side)
	}
}
