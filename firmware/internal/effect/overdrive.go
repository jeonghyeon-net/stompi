package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "overdrive", Title: "Overdrive", Group: "drive",
		About:  "A smooth push in the middles that stays clear",
		New:    newOverdrive,
		Params: driveParams(percentKnob("drive", "Drive", 0, 70), percentKnob("tone", "Tone", 0, 55))})
}

// overdrive is the clipping stage of the classic green overdrive as Yeh, Abel
// and Smith simplify it in "Simplified, physically-informed models of
// distortion and overdrive guitar effects pedals" (DAFx-07): an amplifier
// with diodes across it, whose gain is 1 for the lows and rises with the drive
// above 720 Hz, so that only the mids and highs clip and the clean sound is
// added back. That is its hump in the mids, and why it stays clear. A tone of
// a low pass and a shelf follows.
type overdrive struct {
	drive
	coupling    signal.OnePole
	hump        signal.OnePole // the 4.7 kΩ and 47 nF to ground
	cap         signal.OnePole // the 51 pF across the drive
	bend        signal.Bend
	gain        signal.Smooth
	tone, shelf section
	bent        [4 * MaxFrames]float32
}

func newOverdrive() Block { return &overdrive{coupling: pole(200, 1), hump: pole(720, 4)} }

// diode is the level of the diodes against full scale, for a guitar that
// peaks at -12 dBFS.
const diode = 0.5

func (o *overdrive) Process(x, p []float32, _ *Context) {
	gain := turned(p[0], 11.85, 118)
	o.tone.aim(signal.LowPass, turned(p[1], 700, 7000), 0.5, 0)
	o.shelf.aim(signal.HighShelf, 2500, 0.7071, max(0, 0.12*(p[1]-50)))
	// the cap's corner falls as the drive rises, from 61 kHz to 5.7 kHz
	o.cap.Tune(min(1/(2*math.Pi*max(o.gain.Value-1, 1)*4700*51e-12), 0.45*4*Rate) / 4)
	o.part(x, p)
	o.coupling.HighPass(x)
	v := o.up(x)
	u := o.bent[:len(v)]
	for i := range x {
		g := o.gain.Next(gain) / diode
		for j := 4 * i; j < 4*i+4; j++ {
			_, h := o.hump.Process(v[j])
			u[j], _ = o.cap.Process(g * h)
		}
	}
	o.bend.Process(u)
	for i := range v {
		v[i] += diode * u[i]
	}
	o.down(x, v)
	filtered(x, &o.tone, &o.shelf)
	o.join(x, p, -14)
}
