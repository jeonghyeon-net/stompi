package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "exciter", Title: "Exciter", Group: "equalizer",
		About: "New sparkle on top and weight below",
		New:   func() Block { return &exciter{} },
		Params: []Param{
			percentKnob("highs", "Sparkle", 0, 60),
			{Name: "frequency", Title: "Sparkle from", Unit: "Hz", Min: 700, Max: 7000, Default: 2000, Log: true},
			percentKnob("lows", "Weight", 0, 50),
			{Name: "bass", Title: "Weight up to", Unit: "Hz", Min: 60, Max: 500, Default: 140, Log: true},
			{Name: "level", Title: "Level", Unit: "dB", Min: -12, Max: 12, Default: -5},
		}})
}

// exciter adds what a dull string lacks: the second and third harmonics of
// its highs, made anew, and lows that a soft clipper thickens. Both hear the
// sound at one level, however softly it is played.
type exciter struct {
	high, low          signal.StateVariable
	from, to           glide
	loudHigh, loudLow  crest
	over               signal.Twice
	doubled            [2 * MaxFrames]float32
	bright, levels     [MaxFrames]float32
	dc                 signal.OffsetBlocker
	highs, lows, level ease
}

func (e *exciter) Process(x, p []float32, _ *Context) {
	first := e.from.aim(p[1])
	e.to.aim(p[3])
	release, slow, smooth := pace(20), pace(60), pace(0.7)
	highs, lows, level := 6*p[0]/100, 5*p[2]/100, signal.Gain(p[4])
	for i, dry := range x {
		if e.from.next() || first {
			e.high.Tune(e.from.hz(), math.Sqrt2/2)
		}
		if e.to.next() || first {
			e.low.Tune(e.to.hz(), 1)
		}
		first = false
		_, _, h := e.high.Process(dry)
		loud := e.loudHigh.next(h, release, smooth)
		e.bright[i], e.levels[i] = h/max(loud, 1e-4), loud
		l, _, _ := e.low.Process(dry)
		loud = e.loudLow.next(l, slow, smooth)
		l = signal.Tanh(2*l/max(loud, 1e-4)) * loud
		x[i] = dry + e.lows.next(lows)*l
	}
	bright, doubled := e.bright[:len(x)], e.doubled[:2*len(x)]
	e.over.Up(doubled, bright)
	for i, v := range doubled {
		doubled[i] = sparkle(v)
	}
	e.over.Down(bright, doubled)
	for i, v := range x {
		h := e.dc.Process(bright[i]) * e.levels[i]
		x[i] = (v + e.highs.next(highs)*h) * e.level.next(level)
	}
}

// sparkle turns a wave into its second and third harmonics.
func sparkle(x float32) float32 {
	x = 1.2 * signal.Tanh(x)
	return x * (0.7*x + 1.2*x*x - 0.74)
}

// crest follows the peaks of a wave, too slowly to bend it.
type crest struct{ peak, now float32 }

func (l *crest) next(x, release, smooth float32) float32 {
	l.peak = max(x, -x, l.peak-release*l.peak)
	l.now += smooth * (l.peak - l.now)
	return l.now
}
