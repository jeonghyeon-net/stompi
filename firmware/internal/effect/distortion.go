package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "distortion", Title: "Distortion", Group: "drive",
		About: "Tight clipping with a choice of diodes",
		New:   newDistortion,
		Parameters: driveParameters(percentKnob("gain", "Gain", 0, 45), percentKnob("tone", "Tone", 0, 50),
			switchKnob("clip", "Clip", 0, "silicon", "germanium", "led", "none"))})
}

// clips are the diodes to ground after the amplifier: the level where they
// clip, whether they bend or clip hard, how far off the middle, what they make of the
// highs, and a trim in
// dB that keeps them as loud as each other. None leaves the amplifier's rails.
var clips = [4]struct {
	knee float32
	soft bool
	off  float32
	lean float32 // of the highs, in dB
	trim float32
}{
	{0.5, true, 0, 0, -17.5},
	{0.08, true, 2, -7, -18},
	{1.1, false, 0, 4, -16.5},
	{3, false, 0, 0, -10},
}

// distortion is an op-amp distortion modelled by its blocks, as in Yeh's
// thesis, "Digital implementation of musical distortion circuits by analysis
// and simulation" (Stanford, 2009): a transistor that leans on the upper
// middles, an amplifier with diodes to ground, and a tone that blends a low pass
// with a high pass and leaves a shallow scoop between them.
type distortion struct {
	drive
	coupling, lows, highs signal.OnePole
	push, lean, top       section
	gain, tone            signal.Smooth
	bend                  uneven
	hard                  signal.Clip
	swap                  swap
}

func newDistortion() Block {
	return &distortion{coupling: pole(180, 1), lows: pole(700, 1), highs: pole(900, 1)}
}

func (d *distortion) Process(samples, knobs []float32, _ *Context) {
	want := choice(knobs[2], len(clips))
	clip := clips[d.swap.turn(want)]
	d.push.aim(signal.Bell, 1800, 0.5, 9)
	d.part(samples, knobs)
	d.coupling.HighPass(samples)
	filtered(samples, &d.push)
	d.gain.Scale(samples, turned(knobs[0], 4, 400)/clip.knee)
	values := d.up(samples)
	if clip.soft {
		d.bend.process(values, clip.off)
	} else {
		d.hard.Process(values)
	}
	d.down(samples, values)
	d.lean.aim(signal.HighShelf, 1500, 0.7, clip.lean)
	d.top.aim(signal.LowPass, 4500, 0.6, 0)
	filtered(samples, &d.lean, &d.top)
	d.swap.fade(samples, want, clip.trim)
	for i, y := range samples {
		m := d.tone.Next(knobs[1] / 100)
		l, _ := d.lows.Process(y)
		_, h := d.highs.Process(y)
		samples[i] = (1-m)*l + m*h
	}
	d.join(samples, knobs, 0)
}
