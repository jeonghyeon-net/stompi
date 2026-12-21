package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/dsp"
)

func init() {
	register(&Kind{Name: "overdrive", Title: "Overdrive", Group: "drive", New: func() Block { return &overdrive{} },
		Params: []Param{
			{Name: "drive", Title: "Drive", Unit: "%", Min: 0, Max: 100, Default: 50},
			{Name: "tone", Title: "Tone", Unit: "%", Min: 0, Max: 100, Default: 50},
			levelParam, lowsParam, blendParam,
		}})
}

// overdrive is the clipping stage of the classic green overdrive as Yeh, Abel
// and Smith simplify it in "Simplified, physically-informed models of
// distortion and overdrive guitar effects pedals" (DAFx-07): an amplifier
// with diodes across it, whose gain is 1 for the lows and rises with the drive
// above 720 Hz, so that only the mids and highs clip and the clean sound is
// added back. That is its hump in the mids, and why it stays clear. A tone of
// a low pass and a shelf follows.
type overdrive struct {
	split split
	over  dsp.Oversampler4
	hump  dsp.OnePole // the 4.7 kΩ and 47 nF to ground
	cap   dsp.OnePole // the 51 pF across the drive
	clip  dsp.SoftClip
	gain  dsp.Smooth
	tone  dsp.OnePole
	at    glide
	shelf section
}

// diode is the level of the diodes against full scale, for a guitar that
// peaks at -12 dBFS; trim, in dB, brings the clipped sound back to that.
const diode, trim = 0.5, -16

func (o *overdrive) Process(x, p []float32, _ *Context) {
	drive, bright := p[0]/100, p[1]/100
	gain := float32(11.85 * math.Pow(118/11.85, float64(drive)))
	blend, level := o.split.aim(p[3], p[4], p[2]+trim)
	if o.at.aim(700 * float32(math.Pow(10, float64(bright)))) {
		o.gain.Value = gain
		o.hump.Tune(720.0 / 4)
		o.clip.Knees(diode, diode)
		o.tone.Tune(o.at.hz())
	}
	o.shelf.aim(highShelf, 2500, 0.7071, max(0, 12*(bright-0.5)))
	// the cap's corner falls as the drive rises, from 61 kHz to 5.7 kHz
	o.cap.Tune(min(1/(2*math.Pi*(o.gain.Value-1)*4700*51e-12), 0.45*4*Rate) / 4)
	for i := range x {
		low, high := o.split.parts(x[i])
		g := o.gain.Next(gain)
		v := o.over.Up(high)
		for j := range v {
			v[j] = o.stage(v[j], g)
		}
		y := o.over.Down(v)
		if o.at.next() {
			o.tone.Tune(o.at.hz())
		}
		y, _ = o.tone.Process(y)
		x[i] = o.split.join(low, high, o.shelf.process(y), blend, level)
	}
}

func (o *overdrive) stage(v, g float32) float32 {
	_, h := o.hump.Process(v)
	u, _ := o.cap.Process(g * h)
	return v + o.clip.Process(u)
}
