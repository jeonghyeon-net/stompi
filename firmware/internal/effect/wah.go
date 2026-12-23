package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "wah", Title: "Wah", Group: "filter",
		About: "By a pedal, by your picking or by itself",
		New:   func() Block { return newWah() },
		Parameters: []Parameter{
			switchKnob("mode", "Mode", 0, "envelope", "oscillator", "pedal"),
			Parameter{Name: "sensitivity", Title: "Sensitivity", Unit: "dB", Min: -24, Max: 24, Default: 9}.with("mode", 0),
			{Name: "low", Title: "Low", Unit: "Hz", Min: 80, Max: 1000, Default: 300, Log: true},
			{Name: "high", Title: "High", Unit: "Hz", Min: 500, Max: 5000, Default: 2400, Log: true},
			{Name: "resonance", Title: "Resonance", Min: 0.7, Max: 20, Default: 12, Log: true},
			Parameter{Name: "attack", Title: "Attack", Unit: "ms", Min: 10, Max: 700, Default: 90, Log: true}.with("mode", 0),
			Parameter{Name: "release", Title: "Release", Unit: "ms", Min: 30, Max: 2000, Default: 500, Log: true}.with("mode", 0),
			sweepRate(0.05, 10, 1.5).with("mode", 1),
			sweepSync.with("mode", 1),
			percentKnob("pedal", "Pedal", 0, 50).with("mode", 2).treadle(),
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// wah sweeps the filter of the old pedals with a coil between the low and the
// high frequency: once with every stroke, as a foot rocks to the picking, the further
// the harder it is; with a slow oscillator; or held where the pedal knob puts it.
// Theirs is a low pass with a peak of some 20 dB, wider the higher it is, that keeps
// a share of the highs. A small capacitor before it thins the lows, here a little less than there. The
// filter is the state variable filter of V. Zavalishin, "The Art of VA Filter
// Design", tuned anew for every frame. Each mode makes a position from 0 to 1; a
// switch of mode crossfades the positions, so the filter glides and does not
// click.
type wah struct {
	follower
	foot                           gesture
	hard, reach                    float32 // how hard the last stroke is, and how far down it takes the toe
	oscillator                     oscillator
	mode                           crossfade
	low, high, quality, pedal, wet signal.Smooth
	sensitivity                    signal.Smooth
	thin                           [2]signal.OnePole
	filter                         [2]signal.StateVariable
	frequency                      float32 // where the filter is, for the tests
}

func newWah() *wah {
	wah := &wah{follower: newFollower(), foot: newGesture(), oscillator: newOscillator(1), mode: newCrossfade(0), low: signal.Smooth{Value: signal.Log2(300)},
		high: signal.Smooth{Value: signal.Log2(2400)}, quality: signal.Smooth{Value: 12}, pedal: signal.Smooth{Value: 0.5},
		wet: signal.Smooth{Value: 1}, sensitivity: signal.Smooth{Value: 0.15}}
	for i := range wah.thin {
		wah.thin[i].Tune(150)
	}
	return wah
}

func (w *wah) Process(samples, knobs []float32, context *Context) {
	w.play([][]float32{samples}, knobs, context)
}
func (w *wah) ProcessStereo(left, right, knobs []float32, context *Context) {
	w.play([][]float32{left, right}, knobs, context)
}

func (w *wah) play(sides [][]float32, knobs []float32, context *Context) {
	w.mode.set(knobs[0])
	w.times(2, 200)
	w.foot.deaf = context.New
	w.foot.times(knobs[5], knobs[6])
	frequency := sweepTarget(knobs[7], knobs[8], context)
	low, high := signal.Log2(knobs[2]), signal.Log2(knobs[3])
	for i := range sides[0] {
		heard := center(sides, i)
		// over 60 dB up to full scale
		level := min(max(1+audible(w.next(heard))/10+w.sensitivity.Next(knobs[1]/60), 0), 1)
		press := w.foot.next(heard)
		if w.foot.since == 0 {
			w.hard = 0
		}
		w.hard = max(w.hard, level)
		w.reach += 0.01 * (w.hard - w.reach)
		press *= w.reach
		phase := w.oscillator.next(frequency)
		pedal := w.pedal.Next(knobs[9] / 100)
		var at [2]float32
		for j, mode := range [...]int{w.mode.from, w.mode.to} {
			switch mode {
			case 0:
				at[j] = press
			case 1:
				at[j] = 0.5 + 0.5*signal.Sine(phase)
			default:
				at[j] = pedal
			}
		}
		t := at[0] + w.mode.next()*(at[1]-at[0])
		l := w.low.Next(low)
		w.frequency = signal.Exp2(l + t*(w.high.Next(high)-l))
		peak := w.quality.Next(knobs[4])
		rise := w.frequency / 500
		quality := max(peak/float32(math.Sqrt(float64(1+rise*rise))), 0.5)
		// a high peak stands out, but does not get louder and louder
		gain := 1.4 / float32(math.Sqrt(float64(peak)))
		wet := w.wet.Next(knobs[10] / 100)
		for s, samples := range sides {
			w.filter[s].Tune(w.frequency, quality)
			_, heard := w.thin[s].Process(samples[i])
			low, band, _ := w.filter[s].Process(heard)
			samples[i] = blend(samples[i], soft(gain*(low+rise*band)), wet)
		}
	}
}
