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
			{Name: "harmonics", Title: "Harmonics", Min: 1, Max: notches, Default: 20},
			percentKnob("depth", "Depth", 0, 100),
			{Name: "width", Title: "Width", Unit: "Hz", Min: 5, Max: 50, Default: 6, Log: true},
			percentKnob("hiss", "Hiss", 0, 30),
		}})
}

const notches = 24

// hum takes the hum of the mains out of a guitar: it follows the hum with a wave
// for the mains and for each of its harmonics, and takes them away, as adaptive
// noise cancelling does. The faster they follow, the wider the notch. While a note rings, they hardly do, and
// so take nothing from the notes beside them. Hiss goes with it, by a low pass that
// closes as the note dies away.
type hum struct {
	mains        float32
	turn, wave   [notches][2]float32 // on in a frame, and where they are: cosine and sine
	parts        [notches]float32    // how much each counts
	count, depth ease
	hiss         ease
	input        float32 // its peaks
	peak         float32 // of what comes out
	covered      int     // for how many frames a note, and not only hum, has been heard
	top          signal.StateVariable
}

func (h *hum) tune(mains, count float32) {
	if mains != h.mains {
		h.mains = mains
		for n := range h.turn {
			sine, cosine := math.Sincos(2 * math.Pi * float64(mains) * float64(n+1) / Rate)
			h.turn[n] = [2]float32{float32(cosine), float32(sine)}
		}
	}
	for n := range h.parts {
		if h.parts[n] = min(max(count-float32(n), 0), 1); h.parts[n] == 0 {
			h.wave[n] = [2]float32{}
		}
	}
}

// follow returns the hum of a frame, and lets the waves follow it.
func (h *hum) follow(sample, speed float32, count int) (sum float32) {
	waves, turns, parts := h.wave[:count], h.turn[:count], h.parts[:count]
	for n := range waves {
		sum += parts[n] * waves[n][0]
	}
	rest := speed * (sample - sum)
	for n := range waves {
		turn, wave := &turns[n], &waves[n]
		cosine, sine := wave[0]+parts[n]*rest, wave[1]
		wave[0], wave[1] = turn[0]*cosine-turn[1]*sine, turn[1]*cosine+turn[0]*sine
	}
	return sum
}

func (h *hum) Process(samples, knobs []float32, _ *Context) {
	release := pace(60)
	hiss := 0.55*knobs[4] - 75
	if knobs[4] == 0 {
		hiss = -120
	}
	fall := pace(8)
	for i, x := range samples {
		if count := h.count.next(knobs[1]); i%slab == 0 {
			h.tune(50+10*float32(choice(knobs[0], 2)), count)
		}
		const loud, quiet = 0.01, 0.005
		h.input = max(x, -x, h.input-fall*h.input)
		if h.input < quiet || h.peak < max(quiet, h.input/4) {
			h.covered = 0
		} else if h.peak > loud {
			h.covered++
		}
		speed := 2 * math.Pi / Rate * knobs[3]
		if h.covered > Rate/100 {
			speed *= 0.15
		}
		y := x - h.depth.next(knobs[2]/100)*h.follow(x, speed, min(int(h.count.Value)+1, notches))
		// from 23 kHz down to 700 Hz, an octave for every 2 dB
		open := 14.5 + (ride(&h.peak, louder(y, y), release)-h.hiss.next(hiss))/2
		h.top.Tune(signal.Exp2(min(max(open, 9.5), 14.5)), math.Sqrt2/2)
		samples[i], _, _ = h.top.Process(y)
	}
}
