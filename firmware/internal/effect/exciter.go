package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "exciter", Title: "Exciter", Group: "equalizer",
		About: "New sparkle on top and weight below",
		New:   func() Block { return &exciter{} },
		Parameters: []Parameter{
			percentKnob("highs", "Sparkle", 0, 70),
			{Name: "frequency", Title: "Sparkle from", Unit: "Hz", Min: 700, Max: 7000, Default: 2000, Log: true},
			percentKnob("lows", "Weight", 0, 45),
			{Name: "bass", Title: "Weight up to", Unit: "Hz", Min: 50, Max: 600, Default: 140, Log: true},
			{Name: "level", Title: "Level", Unit: "dB", Min: -12, Max: 12, Default: -7},
		}})
}

// exciter adds what a dull string lacks: the second and third harmonics of
// its highs, made anew, and lows that a soft clipper thickens. A wave that is turned on
// twice and three times as fast, instead of bent, has no differences between the strings
// of a chord, which would crackle.
type exciter struct {
	high, low          signal.StateVariable
	clear              signal.OnePole
	around             signal.Hilbert
	from, to           glide
	loudLow            crest
	over               signal.Twice
	doubled            [2 * MaxFrames]float32
	bright             [MaxFrames]float32
	highs, lows, level ease
}

func (e *exciter) Process(samples, knobs []float32, _ *Context) {
	first := e.from.aim(knobs[1])
	e.to.aim(knobs[3])
	slow, smooth := pace(60), pace(0.7)
	highs, lows := 7.5*knobs[0]/100, 4*knobs[2]/100
	level := signal.Gain(knobs[4] - 0.07*knobs[2])
	bright, doubled := e.bright[:len(samples)], e.doubled[:2*len(samples)]
	e.over.Up(doubled, samples)
	for i, dry := range samples {
		if e.from.next() || first {
			e.clear.Tune(e.from.frequency())
			e.high.Tune(0.5*e.from.frequency(), math.Sqrt2/2) // at twice the rate
		}
		doubled[2*i], doubled[2*i+1] = e.sparkle(doubled[2*i]), e.sparkle(doubled[2*i+1])
		if e.to.next() || first {
			e.low.Tune(e.to.frequency(), math.Sqrt2/2)
		}
		first = false
		l, band, _ := e.low.Process(dry)
		l += math.Sqrt2 * band // which takes nothing from what is above
		loud := e.loudLow.next(l, slow, smooth)
		l = signal.Tanh(2*l/max(loud, 1e-4)) * loud
		samples[i] = dry + e.lows.next(lows)*l
	}
	e.over.Down(bright, doubled)
	for i, v := range samples {
		_, h := e.clear.Process(bright[i])
		samples[i] = (v + e.highs.next(highs)*h) * e.level.next(level)
	}
}

// sparkle turns a wave into its second and third harmonics, as loud as it is, but
// that the hardest picks are held back.
func (e *exciter) sparkle(sample float32) float32 {
	_, _, high := e.high.Process(sample)
	cosine, sine := e.around.Process(high)
	size := float32(math.Sqrt(float64(cosine*cosine+sine*sine))) + 1e-6
	twice, thrice := cosine*cosine-sine*sine, cosine*(cosine*cosine-3*sine*sine)
	return (0.6*size*twice + 0.5*thrice) / (size * size * (1 + 20*size))
}

// intensity follows about how high the peaks of a wave are, by its power, so that where the
// samples lie on the peaks does not matter: that would be heard beside the harmonics.
type intensity struct{ first, power float32 }

func (s *intensity) next(sample, pace float32) float32 {
	s.first += pace * (sample*sample - s.first)
	s.power += pace * (s.first - s.power)
	return 2.3 * float32(math.Sqrt(float64(s.power)))
}

// crest follows the peaks of a wave, too slowly to bend it.
type crest struct{ peak, now float32 }

func (l *crest) next(sample, release, smooth float32) float32 {
	l.peak = max(sample, -sample, l.peak-release*l.peak)
	l.now += smooth * (l.peak - l.now)
	return l.now
}
