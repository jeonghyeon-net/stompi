package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "doom-fuzz", Title: "Doom Fuzz", Group: "drive",
		About: "The string and its octave torn into one wall, with a hole in the middles",
		New:   newDoomFuzz,
		Parameters: driveParameters(percentKnob("expand", "Expand", 0, 60), percentKnob("octave", "Octave", 0, 85),
			switchKnob("voice", "Voice", 0, "scooped", "full"), percentKnob("tone", "Tone", 0, 60))})
}

// doomFuzz splits the wave into two that mirror each other and adds what each
// leaves above its middle, which folds it into the octave above. It hears several strings
// at once, which tear at each other in the fold. The lows of the guitar go round it through
// a fuzz of their own, so that the string stays under its octave. A pair of diodes squares
// the fold, and a notch at 1 kHz takes the middles out.
// Both filters give back the level that they take, or notes up the neck would drown.
type doomFuzz struct {
	drive
	hush                      hush
	coupling, between, dull   signal.OnePole
	neck, notch, weight, tone section
	below, under              section
	gain                      signal.Smooth
	first                     signal.Bend
	fold                      signal.Rectify
	last                      signal.Clip
	swap                      swap
	round, hollow             kept // the sound before and after the neck, and the notch
	lows                      [MaxFrames]float32
}

// kept keeps a sound as loud as it was before a filter took a part of it.
type kept struct {
	before, after touch
	was           [MaxFrames]float32
}

func newKept() kept { return kept{before: newTouch(0.003, 0.05), after: newTouch(0.003, 0.05)} }

// hear takes the sound before the filter.
func (k *kept) hear(samples []float32) {
	for i, v := range samples {
		k.was[i] = k.before.next(v)
	}
}

// keep brings the filtered sound back to its level, at most so many times louder. What
// is as quiet as noise stays so.
func (k *kept) keep(samples []float32, most float32) {
	for i, v := range samples {
		before := k.was[i]
		samples[i] *= min((before+0.0005)/(k.after.next(v)+0.0005), most)
	}
}

func newDoomFuzz() Block {
	return &doomFuzz{hush: newHush(), coupling: pole(30, 1), between: pole(150, 4), dull: pole(8000, 4), round: newKept(), hollow: newKept()}
}

func (d *doomFuzz) Process(samples, knobs []float32, _ *Context) {
	want := choice(knobs[2], 2)
	voice := [2][3]float32{{-20, 2, 3}, {4, 0, 0}}[d.swap.turn(want)]
	d.neck.aim(signal.LowPass, 170, 0.6, 0)
	d.below.aim(signal.LowPass, 130, 0.7071, 0)
	d.under.aim(signal.LowPass, 130, 0.7071, 0)
	d.notch.aim(signal.Bell, 1000, 1.8, voice[0])
	d.weight.aim(signal.LowShelf, 150, 0.7071, voice[1])
	d.tone.aim(signal.LowPass, turned(knobs[3], 1200, 10000), 0.7071, 0)
	d.hush.hear(samples)
	d.part(samples, knobs)
	d.coupling.HighPass(samples)
	lows := d.lows[:len(samples)]
	copy(lows, samples)
	filtered(lows, &d.below, &d.under)
	d.round.hear(samples)
	filtered(samples, &d.neck)
	d.round.keep(samples, 12)
	d.gain.Scale(samples, turned(knobs[0], 1.5, 25))
	values := d.up(samples)
	d.first.Process(values)
	d.fold.Process(values, 0.35+0.0065*knobs[1])
	d.between.HighPass(values)
	d.dull.LowPass(values)
	for i := range values {
		values[i] *= 120
	}
	d.last.Process(values)
	d.down(samples, values)
	for i, low := range lows {
		samples[i] += 0.7 * signal.Bent(30*low)
	}
	d.swap.fade(samples, want, voice[2])
	d.hush.fade(samples)
	d.hollow.hear(samples)
	filtered(samples, &d.notch, &d.weight, &d.tone)
	d.hollow.keep(samples, 3)
	d.join(samples, knobs, -25)
}
