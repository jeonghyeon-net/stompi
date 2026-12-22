package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "hum", Title: "Hum Remover", Group: "utility",
		About: "Takes out the hum of the mains and hiss",
		New:   func() Block { return &hum{} },
		Parameters: []Parameter{
			switchKnob("mains", "Mains", 1, "50 Hz", "60 Hz"),
			{Name: "harmonics", Title: "Harmonics", Min: 1, Max: notches, Default: 12},
			percentKnob("depth", "Depth", 0, 100),
			{Name: "width", Title: "Width", Unit: "Hz", Min: 5, Max: 50, Default: 6, Log: true},
			percentKnob("hiss", "Hiss", 0, 30),
		}})
}

const notches = 24

// hum takes the hum of the mains out of a guitar: a narrow notch at the mains
// and at each of its harmonics, all as wide in Hz so that none rings longer
// than another. While a note covers the hum they close to a fifth, and so take
// nothing from the notes beside them. Hiss goes with it, by a low pass that
// closes as the note dies away.
type hum struct {
	notch [notches]signal.Section
	knobs [4]float32 // Hz, how many, how deep, Hz wide
	hiss  ease
	peak  float32
	loud  bool // a note covers the hum
	top   signal.StateVariable
}

// tune moves the notches a slab on to where the knobs are.
func (h *hum) tune(to [4]float32, frames int) {
	first, part := h.knobs[0] == 0, settle(0.002, frames)
	for i, v := range to {
		if d := v - h.knobs[i]; !first && max(d, -d) > 1e-4*v {
			to[i] = h.knobs[i] + part*d
		}
	}
	if to == h.knobs {
		return
	}
	h.knobs = to
	for n := range h.notch {
		frequency := to[0] * float32(n+1)
		curve := signal.Notch(frequency, frequency/to[3], to[2]*min(max(to[1]-float32(n), 0), 1))
		if first {
			h.notch[n].Set(curve)
		} else {
			h.notch[n].Move(curve, frames)
		}
	}
}

func (h *hum) Process(samples, knobs []float32, _ *Context) {
	var all [notches]*signal.Section
	for n := range all {
		all[n] = &h.notch[n]
	}
	if level := decibels(h.peak); level > -40 {
		h.loud = true
	} else if level < -46 {
		h.loud = false
	}
	width := knobs[3]
	if h.loud {
		width *= 0.2
	}
	for rest := samples; len(rest) > 0; {
		n := min(len(rest), slab)
		h.tune([4]float32{50 + 10*float32(choice(knobs[0], 2)), knobs[1], knobs[2] / 100, width}, n)
		signal.Filter(rest[:n], all[:min(int(h.knobs[1])+1, notches)]...)
		rest = rest[n:]
	}
	release := pace(60)
	hiss := 0.55*knobs[4] - 75
	if knobs[4] == 0 {
		hiss = -120
	}
	for i, y := range samples {
		// from 23 kHz down to 700 Hz, an octave for every 2 dB
		open := 14.5 + (ride(&h.peak, louder(y, y), release)-h.hiss.next(hiss))/2
		h.top.Tune(signal.Exp2(min(max(open, 9.5), 14.5)), math.Sqrt2/2)
		samples[i], _, _ = h.top.Process(y)
	}
}
