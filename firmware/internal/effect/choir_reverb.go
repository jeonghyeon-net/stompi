package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	registerSpace("choir-reverb", "Choir Reverb", "A cathedral that sings your chords back", -0.3, newChoirReverb,
		percentKnob("vowel", "Ooh to aah", 0, 50),
		percentKnob("movement", "Movement", 0, 40),
		Parameter{Name: "size", Title: "Voice", Unit: "%", Min: 70, Max: 150, Default: 100, Log: true},
		percentKnob("vibrato", "Vibrato", 0, 35),
		secondsKnob("decay", "Decay", 0.8, 10, 4.5),
		percentKnob("damping", "Damping", 0, 25),
		preDelayKnob(35), lowKnob(140), highKnob(7000), mixKnob(32))
}

// choirVowels are the resonances of singing tenors on "ooh", "oh" and "aah" in
// Hz, how loud each is in dB, and how sharp, after the table in the manual of
// Csound, "Formant Values".
var choirVowels = [3][5]formant{
	{{350, 0, 7}, {600, -10, 8}, {2700, -17, 20}, {2900, -14, 20}, {3300, -26, 20}},
	{{400, 0, 6}, {800, -6, 8}, {2600, -12, 20}, {2800, -12, 18}, {3000, -26, 20}},
	{{650, 0, 7}, {1080, -3, 9}, {2650, -7, 18}, {2900, -8, 18}, {3250, -22, 20}},
}

type formant struct{ frequency, decibels, quality float32 }

// choirReverb sends the tail of a cathedral through a mouth that opens and closes
// slowly, each side a little at another time, while the lines sway as fast as
// singers do.
type choirReverb struct {
	first  *diffuser
	tank   *tank
	voices [2][5]signal.StateVariable
	levels [2][5]float32
	sway   float32
	drift  [2]drift
}

func newChoirReverb() space {
	return &choirReverb{first: newDiffuser(53), tank: newTank(55, 210), drift: [2]drift{{seed: 41}, {seed: 43}}}
}

func (c *choirReverb) play(left, right, knobs []float32, _ *Context) {
	count := len(left)
	c.first.play(left, right, 0.7, knobs[4])
	vibrato := knobs[3] / 100
	c.tank.play(left, right, tuning{size: 1, decay: knobs[4], bass: 1.1, damp: damping(knobs[5]), depth: 0.0014 * Rate * vibrato * vibrato, rate: 5.2, blur: 0.6})
	c.sway = cycle(c.sway, 0.35*float32(count)/Rate)
	size := signal.Log2(knobs[2] / 100)
	for side, samples := range [2][]float32{left, right} {
		open := knobs[0]/100 + 0.001*knobs[1]*sqrt(knobs[1])*signal.Sine(c.sway+0.3*float32(side))
		at := 2 * min(max(open, 0), 1)
		from := min(int(at), 1)
		part := at - float32(from)
		var steps [5]float32
		levels := &c.levels[side]
		for f := range steps {
			a, b := choirVowels[from][f], choirVowels[from+1][f]
			frequency := signal.Exp2(blend(signal.Log2(a.frequency), signal.Log2(b.frequency), part) + size)
			quality := blend(a.quality, b.quality, part)
			c.voices[side][f].Tune(frequency, 0.5*quality)
			// the band of the filter is as high as its quality; a tail has less on top
			level := signal.Gain(blend(a.decibels, b.decibels, part)) / (0.5 * quality)
			if f > 1 {
				level *= 4
			}
			steps[f] = (level - levels[f]) / float32(count)
		}
		for i, v := range samples {
			sum := 0.06 * v
			for f := range levels {
				levels[f] += steps[f]
				low, band, _ := c.voices[side][f].Process(v)
				sum += levels[f] * band
				if f == 0 { // the chest sounds below the mouth
					sum += 0.4 * low
				}
			}
			samples[i] = sum
		}
	}
}
