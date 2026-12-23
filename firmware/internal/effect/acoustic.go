package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "acoustic", Title: "Acoustic", Group: "filter",
		About: "Gives an electric the body of an acoustic",
		New:   func() Block { return newAcoustic() },
		Parameters: []Parameter{
			percentKnob("body", "Body", 0, 75),
			{Name: "size", Title: "Size", Unit: "%", Min: 40, Max: 200, Default: 100, Log: true},
			percentKnob("scoop", "Scoop", 0, 25),
			{Name: "top", Title: "Top", Unit: "dB", Min: -12, Max: 15, Default: 5},
			percentKnob("enhance", "Enhance", 0, 65),
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// acoustic plays an electric guitar into a wooden body, with a glassy top and
// the highs of a fresh string, which it makes from the ones below them, most
// of all as the string is plucked. Its strings die sooner than electric ones, since
// the top takes from them what it sounds with: the more body, the sooner.
type acoustic struct {
	responses
	follower
	slow               signal.Envelope
	struck             struck
	gone               float32 // how far a note is turned down since, in dB
	sides              [2]acousticSide
	body, enhance, wet ease
	woods              [2][MaxFrames]float32
	enhanced, wets     [MaxFrames]float32
	levels             [MaxFrames]float32
}

type acousticSide struct {
	low, air, chest, scoop, top section
	dull                        [2]section
	bright, glass               signal.OnePole
	around                      signal.Hilbert
	power                       float32 // of the highs, of late
	mixed, high                 [MaxFrames]float32
}

// wood is the response of a guitar's body. Measured ones, of a microphone
// against the pickup of the same guitar, are hundreds of resonances at once: much
// like noise that falls by 60 dB in 80 ms, with bells over it. The seed is one
// that treats the notes of a guitar evenly.
func wood() []float32 {
	const taps, half = 2880, 720
	chance, response, power := drift{seed: 625}, make([]float32, taps), 0.0
	for i := range response {
		value := (2*chance.random() - 1) * signal.Gain(-60*float32(i)/(0.08*Rate))
		response[i] = value * curve(min(float32(taps-i)/half, 1))
		power += float64(response[i] * response[i])
	}
	for i := range response {
		response[i] /= float32(math.Sqrt(power))
	}
	return response
}

var woodRecipe = &recipe{
	sides: 2,
	knobs: []int{1},
	room:  func(taps int) (least, most int) { return taps, 2 * taps },
	taps:  func(taps int, knobs shape) int { return int(float32(taps) * knobs[0] / 100) },
	// a bigger body sounds lower, and for longer
	make: func(response []float32, knobs shape, _ *impulse) []float32 {
		resized := signal.Resample(response, float64(100/knobs[0]))
		loud := signal.Gain(-3.0103 * signal.Log2(knobs[0]/100))
		for i := range resized {
			resized[i] *= loud
		}
		return resized
	},
}

func newAcoustic() *acoustic {
	acoustic := &acoustic{follower: newFollower(), struck: newStruck()}
	acoustic.hold(&impulse{channels: [][]float32{wood()}}, woodRecipe)
	acoustic.times(1, 60)
	acoustic.slow.Times(0.03, 0.06)
	for i := range acoustic.sides {
		acoustic.sides[i].bright.Tune(2500)
		acoustic.sides[i].glass.Tune(4000)
	}
	return acoustic
}

func (a *acoustic) Process(samples, knobs []float32, _ *Context) { a.process(knobs, samples) }

func (a *acoustic) ProcessStereo(left, right, knobs []float32, _ *Context) {
	a.process(knobs, left, right)
}

func (a *acoustic) process(knobs []float32, sides ...[]float32) {
	count, size := len(sides[0]), knobs[1]/100
	wooden := 3 * knobs[0] / 100 * float32(math.Sqrt(float64(knobs[0]/100)))
	a.turn(knobs, count)
	var woods [2][]float32
	for j, samples := range sides {
		woods[j] = a.woods[j][:count]
		copy(woods[j], samples)
	}
	a.convolve(woods[:len(sides)]...)
	down, up := pace(5), pace(0.5)
	loud := float32(0)
	for i := range count {
		heard := center(sides, i)
		// 9 dB a second at most, and 12 in all
		gone := 0.09 * knobs[0] * min(float32(a.struck.next(heard))/Rate, 1.3)
		if gone < a.gone {
			a.gone += up * (gone - a.gone)
		} else {
			a.gone += down * (gone - a.gone)
		}
		level := a.next(heard)
		a.levels[i] = level + 0.001
		pluck := max(level-a.slow.Next(heard), 0) / a.levels[i]
		body := a.body.next(wooden)
		a.enhanced[i], a.wets[i] = a.enhance.next(knobs[4]*knobs[4]/6500)*(6+4*pluck), a.wet.next(knobs[5]/100)
		if i%2 == 0 { // often enough
			loud = 1.24 * fromDecibels(-a.gone) / ((1 + 0.2*body) * float32(math.Sqrt(float64(1+body*body))))
		}
		for j, samples := range sides {
			side := &a.sides[j]
			side.mixed[i] = loud * (samples[i] + body*woods[j][i])
		}
	}
	for j, samples := range sides {
		side := &a.sides[j]
		mixed, high := side.mixed[:count], side.high[:count]
		side.low.aim(signal.HighPass, 90/size, 0.9, 0)
		side.air.aim(signal.Bell, 102/size, 4, 0.08*knobs[0])
		side.chest.aim(signal.Bell, 190/size, 2.5, 0.16*knobs[0])
		side.scoop.aim(signal.Bell, 540/size, 0.8, -0.19*knobs[2])
		side.top.aim(signal.HighShelf, 2200, 0.5, knobs[3])
		copy(high, mixed)
		for i, quality := range [2]float32{0.541, 1.307} { // nothing whose octave folds back
			side.dull[i].aim(signal.LowPass, 9000, quality, 0)
		}
		filtered(high, &side.dull[0], &side.dull[1])
		side.shine(mixed, high, a.levels[:count], a.enhanced[:count])
		filtered(mixed, &side.low, &side.air, &side.chest, &side.scoop, &side.top)
		for i := range samples {
			samples[i] = blend(samples[i], soft(mixed[i]), a.wets[i])
		}
	}
}

// shine adds the highs of a string and as many an octave up. A wave that turns twice as
// fast, instead of a bent one, has no differences between the strings of a chord, which
// would crackle. The louder they are against the whole sound, the more they are held back.
func (s *acousticSide) shine(mixed, samples, levels, enhanced []float32) {
	steady, power := pace(6), s.power
	for i, sample := range samples {
		_, high := s.bright.Process(sample)
		cosine, sine := s.around.Process(high)
		size, level := cosine*cosine+sine*sine, levels[i]
		power += steady * (size - power)
		whole := float32(math.Sqrt(float64(0.5*(size+power) + 1e-12)))
		_, glass := s.glass.Process((0.5*cosine*whole + 0.3*(cosine*cosine-sine*sine)) * level / (whole * (level + 3*whole)))
		mixed[i] += enhanced[i] * glass
	}
	s.power = power
}
