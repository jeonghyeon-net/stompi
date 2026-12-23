package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	registerSpace("choir-reverb", "Choir Reverb", "A cathedral that sings your chords back", -0.2, newChoirReverb,
		percentKnob("vowel", "Ooh to aah", 0, 60),
		percentKnob("movement", "Movement", 0, 50),
		Parameter{Name: "size", Title: "Voice", Unit: "%", Min: 55, Max: 180, Default: 100, Log: true},
		percentKnob("vibrato", "Vibrato", 0, 40),
		secondsKnob("decay", "Decay", 0.8, 12, 5),
		percentKnob("damping", "Damping", 0, 25),
		preDelayKnob(20), lowKnob(90), highKnob(8000, 8000), mixKnob(62))
}

// choirVowels are the resonances of singing tenors on "ooh", "oh" and "aah" in
// Hz, how loud each is in dB, and how sharp, after the table in the manual of
// Csound, "Formant Values", but for an "ooh" with rounder lips.
var choirVowels = [3][5]formant{
	{{350, 0, 7}, {600, -12, 8}, {2700, -30, 20}, {2900, -28, 20}, {3300, -40, 20}},
	{{400, 0, 6}, {800, -6, 8}, {2600, -12, 20}, {2800, -12, 18}, {3000, -26, 20}},
	{{650, 0, 7}, {1080, -3, 9}, {2650, -7, 18}, {2900, -8, 18}, {3250, -22, 20}},
}

type formant struct{ frequency, decibels, quality float32 }

// choirReverb sends the tail of a cathedral through a mouth that opens and closes
// slowly, each side a little at another time. Three singers stand on each side, none
// of whom sways as fast or as far as another. Each hears another line of the tank, so
// that they never cancel each other out for long.
type choirReverb struct {
	first  *diffuser
	tank   *tank
	singer [2][3]chorister
	mouths [2][5]signal.StateVariable
	levels [2][5]float32
	sway   float32
	even   *steadier
}

func (c *choirReverb) steadied() *steadier { return c.even }

// chorister sways at a rate in Hz, some more than others.
type chorister struct {
	air                         *signal.Ring
	rate, part, phase, at, loud float32
}

func newChoirReverb() space {
	choir := &choirReverb{first: newDiffuser(53), tank: newTank(55, 210), even: newSteadier(0, 1.1)}
	choir.singer = [2][3]chorister{
		{{rate: 4.8, part: 1}, {rate: 5.5, part: 0.7}, {rate: 5.9, part: 1.2}},
		{{rate: 5.1, part: 1.1}, {rate: 5.7, part: 0.8}, {rate: 5.3, part: 0.9}},
	}
	for side := range choir.singer {
		for i := range choir.singer[side] {
			choir.singer[side][i].air = signal.NewRing(0.01 * Rate)
		}
	}
	return choir
}

func (c *choirReverb) play(left, right, knobs []float32, _ *Context) {
	count := len(left)
	c.first.play(left, right, 0.7, knobs[4])
	c.tank.read(count, tuning{size: 1, decay: knobs[4], bass: 1.1, damp: damping(knobs[5]), depth: 0.000002 * Rate * knobs[1], rate: 0.6, blur: 0.6})
	for side := range c.singer {
		for i := range c.singer[side] {
			var v [slab]float32
			copy(v[:], c.tank.outputs[2*i+side][:])
			if i == 1 {
				for j := range v {
					v[j] -= c.tank.outputs[6+side][j]
				}
			}
			c.singer[side][i].air.Write(v[:count])
		}
	}
	c.tank.write(left, right)
	vibrato := 0.044 * (0.03 + knobs[3]/100) // of the pitch
	c.sway = cycle(c.sway, (0.2+0.00012*knobs[1]*knobs[1])*float32(count)/Rate)
	size := signal.Log2(knobs[2] / 100)
	for side, samples := range [2][]float32{left, right} {
		clear(samples)
		for i := range c.singer[side] {
			singer := &c.singer[side][i]
			singer.phase = cycle(singer.phase, singer.rate*float32(count)/Rate)
			to := 4 + vibrato*singer.part*Rate/(2*math.Pi*singer.rate)*(1+signal.Sine(singer.phase))
			loud := 1.15 * c.tank.level * (1 + 0.008*knobs[3]*singer.part*signal.Sine(singer.phase-0.25))
			if singer.at == 0 {
				singer.at, singer.loud = to, loud
			}
			var voice [slab]float32
			singer.air.Read(voice[:count], singer.at, to)
			for j, v := range voice[:count] {
				samples[j] += (singer.loud + (loud-singer.loud)*float32(j)/float32(count)) * v
			}
			singer.at, singer.loud = to, loud
		}
		sway := signal.Sine(c.sway + 0.3*float32(side))
		open := knobs[0]/100 + 0.001*knobs[1]*sqrt(knobs[1])*sway
		at := 2 * min(max(open, 0), 1)
		from := min(int(at), 1)
		part := at - float32(from)
		var steps [5]float32
		levels := &c.levels[side]
		for f := range steps {
			a, b := choirVowels[from][f], choirVowels[from+1][f]
			frequency := signal.Exp2(blend(signal.Log2(a.frequency), signal.Log2(b.frequency), part) + size)
			quality := blend(a.quality, b.quality, part)
			quality *= [5]float32{0.42, 0.8, 0.7, 0.7, 0.7}[f]
			c.mouths[side][f].Tune(frequency, quality)
			// the band of the filter is as high as its quality; a tail has less on top
			level := signal.Gain(blend(a.decibels, b.decibels, part)) / quality * (1 + 0.009*knobs[1]*sway) // wide open is louder
			if f > 1 {
				level *= 4
			}
			if f == 1 {
				level *= 2.8
			}
			if f%2 == 1 {
				level = -level // or neighbors would cancel out where they meet
			}
			steps[f] = (level - levels[f]) / float32(count)
		}
		for i, v := range samples {
			sum := -0.15 * v
			for f := range levels {
				levels[f] += steps[f]
				low, band, _ := c.mouths[side][f].Process(v)
				sum += levels[f] * band
				if f == 0 { // the chest sounds below the mouth
					sum += 0.4 * low
				}
			}
			samples[i] = sum
		}
	}
}
