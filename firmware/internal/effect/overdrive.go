package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "overdrive", Title: "Overdrive", Group: "drive",
		About:      "The nasal middles of the green classic, squeezed until they sing",
		New:        newOverdrive,
		Parameters: driveParameters(percentKnob("drive", "Drive", 0, 65), percentKnob("tone", "Tone", 0, 45))})
}

// overdrive is the clipping stage of the classic green overdrive as Yeh, Abel
// and Smith simplify it in "Simplified, physically-informed models of
// distortion and overdrive guitar effects pedals" (DAFx-07): an amplifier
// with diodes across it, whose gain is 1 for the lows and rises with the drive
// above 720 Hz, so that only the middles and highs clip and the clean sound is
// added back, here less of it than in the circuit. That is its hump in the middles. A tone of
// a low pass and a shelf follows.
type overdrive struct {
	drive
	coupling          signal.OnePole
	hump              signal.OnePole // the 4.7 kΩ and 47 nF to ground
	cap               signal.OnePole // the 51 pF across the drive
	bend              signal.Bend
	gain              signal.Smooth
	nose, tone, shelf section
	bent              [4 * MaxFrames]float32
}

func newOverdrive() Block { return &overdrive{coupling: pole(40, 1), hump: pole(720, 4)} }

// diode is the level of the diodes against full scale, for a guitar that
// peaks at -12 dBFS.
const diode = 0.5

func (o *overdrive) Process(samples, knobs []float32, _ *Context) {
	gain := turned(knobs[0], 5, 200)
	o.nose.aim(signal.Bell, 800, 1.4, 6)
	o.tone.aim(signal.LowPass, turned(knobs[1], 500, 8000), 0.5, 0)
	o.shelf.aim(signal.HighShelf, 2500, 0.7071, max(0, 0.12*(knobs[1]-50)))
	// the cap's corner falls as the drive rises, from 61 kHz to 5.7 kHz
	o.cap.Tune(min(1/(2*math.Pi*max(o.gain.Value-1, 1)*4700*51e-12), 0.45*4*Rate) / 4)
	o.part(samples, knobs)
	o.coupling.HighPass(samples)
	values := o.up(samples)
	bent := o.bent[:len(values)]
	for i := range samples {
		g := o.gain.Next(gain) / diode
		for j := 4 * i; j < 4*i+4; j++ {
			_, h := o.hump.Process(values[j])
			bent[j], _ = o.cap.Process(g * h)
		}
	}
	o.bend.Process(bent)
	for i := range values {
		values[i] = 0.2*values[i] + diode*bent[i]
	}
	o.down(samples, values)
	filtered(samples, &o.nose, &o.tone, &o.shelf)
	o.join(samples, knobs, -14.4)
}
