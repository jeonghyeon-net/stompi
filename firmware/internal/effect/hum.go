package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/dsp"
)

func init() {
	register(&Kind{Name: "hum", Title: "Hum Remover", Group: "utility",
		About: "Takes out the hum of the mains and hiss",
		New:   func() Block { return &hum{} },
		Params: []Param{
			switchKnob("mains", "Mains", 1, "50 Hz", "60 Hz"),
			{Name: "harmonics", Title: "Harmonics", Min: 1, Max: notches, Default: 12},
			percentKnob("depth", "Depth", 0, 100),
			{Name: "width", Title: "Width", Unit: "Hz", Min: 4, Max: 60, Default: 8, Log: true},
			percentKnob("hiss", "Hiss", 0, 30),
		}})
}

const notches = 24

// hum takes the hum of the mains out of a guitar: a narrow notch at the mains
// and at each of its harmonics, all as wide in Hz so that none rings longer
// than another. Hiss goes with it, by a low pass that closes as the
// note dies away.
type hum struct {
	notch              [notches]dsp.SVF
	q                  [notches]float32
	mains, width       glide
	count, depth, hiss ease
	peak               float32
	top                dsp.SVF
}

func (h *hum) Process(x, p []float32, _ *Context) {
	first := h.mains.aim(50 + 10*float32(choice(p[0], 2)))
	h.width.aim(p[3])
	depth := p[2] / 100
	release := pace(60)
	hiss := 0.6*p[4] - 50
	if p[4] == 0 {
		hiss = -120
	}
	for i, y := range x {
		moved := h.mains.next()
		if h.width.next() || moved || first {
			first = false
			mains, width := h.mains.hz(), h.width.hz()
			for n := range h.notch {
				at := mains * float32(n+1)
				h.q[n] = width / at
				h.notch[n].Tune(at, 1/h.q[n])
			}
		}
		count, d := h.count.next(p[1]), h.depth.next(depth)
		for n := range min(int(count)+1, notches) {
			_, band, _ := h.notch[n].Process(y)
			y -= d * min(count-float32(n), 1) * h.q[n] * band
		}
		// from 23 kHz down to 700 Hz, an octave for every 3 dB
		open := 14.5 + (ride(&h.peak, louder(y, y), release)-h.hiss.next(hiss))/3
		h.top.Tune(dsp.Exp2(min(max(open, 9.5), 14.5)), math.Sqrt2/2)
		x[i], _, _ = h.top.Process(y)
	}
}
