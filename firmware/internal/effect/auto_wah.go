package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "auto-wah", Title: "Envelope Filter", Group: "filter",
		About: "A filter that opens as you pick",
		New:   func() Block { return newAutowah() },
		Params: []Param{
			switchKnob("type", "Type", 0, filterTypes...),
			switchKnob("direction", "Direction", 0, "up", "down"),
			{Name: "sensitivity", Title: "Sensitivity", Unit: "dB", Min: -24, Max: 24, Default: 6},
			hzKnob("frequency", "Frequency", 60, 1000, 160),
			{Name: "range", Title: "Range", Unit: "octaves", Min: 0.5, Max: 6, Default: 4.5},
			resonanceKnob("peak", "Peak", 16, 7),
			msKnob("attack", "Attack", 1, 200, 3),
			msKnob("decay", "Decay", 20, 1500, 120),
			{Name: "drive", Title: "Drive", Unit: "dB", Min: 0, Max: 36, Default: 12},
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// autowah is a funky filter that every note opens and lets fall shut, or the
// other way round. It follows the level itself, not its dB as the wah does,
// so it quacks: it snaps open and is shut again while the note still sounds.
// The sound is driven on its way in, which gives the filter harmonics to
// bite on, and again on its way out, both at twice the rate.
type autowah struct {
	follower
	filter                                           typed
	over                                             [2]signal.Twice
	doubled                                          [2][2 * MaxFrames]float32
	wets                                             [MaxFrames]float32
	sensitivity, direction, base, span, in, out, wet signal.Smooth
}

func newAutowah() *autowah {
	return &autowah{follower: newFollower(), filter: newTyped(0, 7), sensitivity: signal.Smooth{Value: 2},
		base: signal.Smooth{Value: signal.Log2(160)}, span: signal.Smooth{Value: 4.5}, in: signal.Smooth{Value: 4}, out: signal.Smooth{Value: makeup(4)}, wet: signal.Smooth{Value: 1}}
}

func (a *autowah) Process(x, p []float32, c *Context)          { a.play([][]float32{x}, p) }
func (a *autowah) ProcessStereo(l, r, p []float32, c *Context) { a.play([][]float32{l, r}, p) }

func (a *autowah) play(sides [][]float32, p []float32) {
	a.times(p[6], p[7])
	kind, sensitivity, base, drive := choice(p[0], 3), 3*signal.Gain(p[2]), signal.Log2(p[3]), signal.Gain(p[8])
	level := makeup(drive)
	for s, x := range sides {
		a.over[s].Up(a.doubled[s][:], x)
	}
	for i := range sides[0] {
		t := signal.Tanh(a.sensitivity.Next(sensitivity) * a.next(center(sides, i)))
		t += a.direction.Next(p[1]) * (1 - 2*t)
		hz := signal.Exp2(a.base.Next(base) + t*a.span.Next(p[4]))
		// at twice the rate, half the frequency
		a.filter.tune(0.5*min(hz, 12000), p[5], kind)
		in, out := a.in.Next(drive), 1.6*a.out.Next(level)
		for s := range sides {
			pair := a.doubled[s][2*i : 2*i+2]
			for j, v := range pair {
				pair[j] = out * signal.Tanh(a.filter.process(s, signal.Tanh(in*v)))
			}
		}
		a.wets[i] = a.wet.Next(p[9] / 100)
	}
	for s, x := range sides {
		mixDown(&a.over[s], x, a.doubled[s][:], a.wets[:])
	}
}
