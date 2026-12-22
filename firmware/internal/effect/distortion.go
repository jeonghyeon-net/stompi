package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "distortion", Title: "Distortion", Group: "drive",
		About: "Tight clipping with a choice of diodes",
		New:   newDistortion,
		Params: driveParams(percentKnob("gain", "Gain", 0, 60), percentKnob("tone", "Tone", 0, 50),
			switchKnob("clip", "Clip", 0, "silicon", "germanium", "led", "none"))})
}

// clips are the diodes to ground after the amplifier: the level where they
// clip, whether they bend or clip hard, how far off the middle, and a trim in
// dB that keeps them as loud as each other. None leaves the amplifier's rails.
var clips = [4]struct {
	knee float32
	soft bool
	off  float32
	trim float32
}{
	{0.5, true, 0, -17.5},
	{0.08, true, 2, -18},
	{1.6, false, 0, -17},
	{6, false, 0, -15},
}

// distortion is an op-amp distortion modelled by its blocks, as in Yeh's
// thesis, "Digital implementation of musical distortion circuits by analysis
// and simulation" (Stanford, 2009): a transistor that leans on the upper
// mids, an amplifier with diodes to ground, and a tone that blends a low pass
// with a high pass and leaves a shallow scoop between them.
type distortion struct {
	drive
	coupling, lows, highs signal.OnePole
	push                  section
	gain, tone            signal.Smooth
	bend                  uneven
	hard                  signal.Clip
	swap                  swap
}

func newDistortion() Block {
	return &distortion{coupling: pole(320, 1), lows: pole(700, 1), highs: pole(900, 1)}
}

func (d *distortion) Process(x, p []float32, _ *Context) {
	want := choice(p[2], len(clips))
	c := clips[d.swap.turn(want)]
	d.push.aim(signal.Bell, 1800, 0.5, 9)
	d.part(x, p)
	d.coupling.HighPass(x)
	filtered(x, &d.push)
	d.gain.Scale(x, turned(p[0], 4, 400)/c.knee)
	v := d.up(x)
	if c.soft {
		d.bend.process(v, c.off)
	} else {
		d.hard.Process(v)
	}
	d.down(x, v)
	d.swap.fade(x, want, c.trim)
	for i, y := range x {
		m := d.tone.Next(p[1] / 100)
		l, _ := d.lows.Process(y)
		_, h := d.highs.Process(y)
		x[i] = (1-m)*l + m*h
	}
	d.join(x, p, 0)
}
