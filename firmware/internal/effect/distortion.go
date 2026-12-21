package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/dsp"
)

func init() {
	register(&Kind{Name: "distortion", Title: "Distortion", Group: "drive", New: func() Block { return &distortion{} },
		Params: []Param{
			{Name: "gain", Title: "Gain", Unit: "%", Min: 0, Max: 100, Default: 60},
			{Name: "tone", Title: "Tone", Unit: "%", Min: 0, Max: 100, Default: 50},
			levelParam,
			{Name: "clip", Title: "Clip", Choices: []string{"silicon", "germanium", "led", "none"}, Max: 3},
			lowsParam, blendParam,
		}})
}

// clips are the diodes to ground after the amplifier, as the levels they
// bend towards above and below, with a trim in dB that keeps them as loud
// as each other. Germanium bends early and unevenly; none leaves the
// amplifier's rails.
var clips = [4]struct{ up, down, trim float32 }{
	{0.5, 0.5, -16.5},
	{0.25, 0.5, -13.5},
	{1.2, 1.2, -23.5},
	{rails, rails, -32},
}

// rails is where the amplifier clips, against the diodes' 0.5: ±4.5 V
// against ±0.6 V. With the diodes it never gets there, and clipping twice
// would only make more harmonics to fold back.
const rails = 3.75

// distortion is an op-amp distortion modelled by its blocks, as in Yeh's
// thesis, "Digital implementation of musical distortion circuits by analysis
// and simulation" (Stanford, 2009): an amplifier whose gain to ground goes
// through two legs, one from 60 Hz and one from 1.5 kHz, so that it tightens
// the lows and leans on the highs; whose bandwidth narrows as its gain rises;
// and diodes to ground that clip it, or without them its rails. A low pass
// follows, the filter of such pedals turned the other way.
// oversampled is how many times the rate distortion and fuzz clip at.
const oversampled = 8

type distortion struct {
	split      split
	over       dsp.Oversampler8
	leg1, leg2 dsp.OnePole
	width      dsp.OnePole
	rail       dsp.HardClip
	diodes     dsp.SoftClip
	g1, g2     dsp.Smooth
	swap       swap
	tone       dsp.OnePole
	at         glide
	dc         dsp.OnePole
}

func (d *distortion) Process(x, p []float32, _ *Context) {
	// the resistance of the gain knob, from 100 Ω to 100 kΩ
	r := 100e3 * float32(math.Pow(1000, float64(p[0]/100-1)))
	g1, g2 := r/560, r/47
	want := choice(p[3], len(clips))
	blend, level := d.split.aim(p[4], p[5], p[2]+clips[d.swap.now].trim)
	if d.at.aim(500 * float32(math.Pow(24, float64(p[1]/100)))) {
		d.g1.Value, d.g2.Value = g1, g2
		d.leg1.Tune(60.0 / oversampled)
		d.leg2.Tune(1539.0 / oversampled)
		d.dc.Tune(10)
		d.tone.Tune(d.at.hz())
	}
	// an op-amp of 1 MHz gain-bandwidth
	d.width.Tune(min(1e6/(1+d.g1.Value+d.g2.Value), 0.45*oversampled*Rate) / oversampled)
	for i := range x {
		low, high := d.split.parts(x[i])
		c, fade, changed := d.swap.next(want)
		if changed {
			d.diodes.Knees(clips[c].up, clips[c].down)
			level = dsp.DB(p[2] + clips[c].trim)
		}
		g1, g2 := d.g1.Next(g1), d.g2.Next(g2)
		v := d.over.Up(high)
		for j := range v {
			v[j] = d.stage(v[j], g1, g2, c)
		}
		y := d.over.Down(v)
		if d.at.next() {
			d.tone.Tune(d.at.hz())
		}
		y, _ = d.tone.Process(y)
		_, y = d.dc.Process(y)
		x[i] = d.split.join(low, high, fade*y, blend, level)
	}
}

func (d *distortion) stage(v, g1, g2 float32, c int) float32 {
	_, h1 := d.leg1.Process(v)
	_, h2 := d.leg2.Process(v)
	u, _ := d.width.Process(v + g1*h1 + g2*h2)
	if c == len(clips)-1 {
		return rails * d.rail.Process(u/rails)
	}
	return d.diodes.Process(u)
}
