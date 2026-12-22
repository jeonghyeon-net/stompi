package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "widener", Title: "Stereo Widener", Group: "utility",
		About: "Makes the picture wider and keeps the lows centred",
		New:   func() Block { return wide(&widener{line: signal.NewDelay(Rate / 20)}) },
		Params: []Param{
			percentKnob("width", "Width", 0, 70),
			{Name: "spread", Title: "Spread", Unit: "ms", Min: 0.5, Max: 35, Default: 11, Log: true},
			{Name: "lows", Title: "Mono below", Unit: "Hz", Min: 20, Max: 2000, Default: 120, Log: true},
		}})
}

// widener makes a wide sound of a mono one: a late copy, its phase stirred by
// all-passes, goes to the left as it is and to the right upside down. Added up
// to mono the two cancel and only the sound that came in is left. The lows
// stay in the middle.
type widener struct {
	line   *signal.Delay
	stir   [4]signal.Allpass
	cut    signal.StateVariable
	hz     glide
	spread float32 // log2 ms
	width  ease
}

// stirs are where the all-passes turn the phase, in Hz.
var stirs = [4]float32{signal.AllpassGain(250), signal.AllpassGain(800), signal.AllpassGain(2200), signal.AllpassGain(6000)}

func (w *widener) ProcessStereo(l, r, p []float32, _ *Context) {
	first := w.hz.aim(p[2])
	spread := signal.Log2(p[1])
	if first {
		w.spread = spread
	}
	for i := range l {
		if w.hz.next() || first {
			first = false
			w.cut.Tune(w.hz.hz(), math.Sqrt2/2)
		}
		mid, side := 0.5*(l[i]+r[i]), 0.5*(l[i]-r[i])
		w.line.Write(mid)
		w.spread += 0.001 * (spread - w.spread)
		late := w.line.Read(signal.Exp2(w.spread) * (Rate / 1000))
		for n := range w.stir {
			late = w.stir[n].Process(late, stirs[n])
		}
		width := w.width.next(p[0] / 70)
		_, _, side = w.cut.Process(side + width*late)
		// as loud as it came in
		g := 1 / (1 + 0.25*width*width)
		l[i], r[i] = g*(mid+side), g*(mid-side)
	}
}
