package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "auto-wah", Title: "Envelope Filter", Group: "filter",
		About: "A filter that opens as you pick",
		New:   func() Block { return newAutoWah() },
		Parameters: []Parameter{
			switchKnob("type", "Type", 1, filterTypes...),
			switchKnob("direction", "Direction", 0, "up", "down"),
			{Name: "sensitivity", Title: "Sensitivity", Unit: "dB", Min: -24, Max: 24, Default: 3},
			frequencyKnob("frequency", "Frequency", 60, 1000, 300),
			{Name: "range", Title: "Range", Unit: "octaves", Min: 0.5, Max: 7, Default: 5.5},
			resonanceKnob("peak", "Peak", 20, 9),
			timeKnob("attack", "Attack", 5, 500, 20),
			timeKnob("decay", "Decay", 20, 1500, 130),
			{Name: "drive", Title: "Drive", Unit: "dB", Min: 0, Max: 36, Default: 24},
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// autoWah is a funky filter that every note opens and lets fall shut, or the
// other way round, the further the harder it is picked. It quacks: it snaps open
// and is shut again while the note still sounds. A sound that swells opens it a little.
// The other way round it rests where a guitar still sounds, dives and climbs back.
// The sound is driven on its way in, which gives the filter harmonics to
// bite on, and again on its way out, both at twice the rate.
type autoWah struct {
	follower
	gesture                        gesture
	hard, reach                    float32 // how hard the last stroke is, and how far it opens
	frequency                      float32 // where the filter is, for the tests
	filter                         typed
	most, rest                     signal.Smooth // how high it opens, and where it rests the other way round
	over                           [2]signal.Twice
	doubled                        [2][2 * MaxFrames]float32
	wets                           [MaxFrames]float32
	sensitivity                    signal.Smooth
	direction, base, span, in, wet signal.Smooth
}

func newAutoWah() *autoWah {
	autoWah := &autoWah{follower: newFollower(), gesture: newGesture(), filter: newTyped(1, 9),
		base: signal.Smooth{Value: signal.Log2(300)}, span: signal.Smooth{Value: 5.5}, in: signal.Smooth{Value: 15.8}, wet: signal.Smooth{Value: 1}, most: signal.Smooth{Value: highest[1]}, rest: signal.Smooth{Value: rests[1]}}
	autoWah.filter.loud = [3]float32{1.3, 1.6, 1.4}
	return autoWah
}

// highest is how high each type opens, and rests is where it stays the other way
// round, in octaves above 1 Hz: a guitar has nothing further up.
var (
	highest = [3]float32{signal.Log2(12000), signal.Log2(4500), signal.Log2(3500)}
	rests   = [3]float32{signal.Log2(3500), signal.Log2(2000), signal.Log2(900)}
)

func (a *autoWah) Process(samples, knobs []float32, context *Context) {
	a.play([][]float32{samples}, knobs, context)
}
func (a *autoWah) ProcessStereo(left, right, knobs []float32, context *Context) {
	a.play([][]float32{left, right}, knobs, context)
}

func (a *autoWah) play(sides [][]float32, knobs []float32, context *Context) {
	a.gesture.deaf = context.New
	a.times(2, 200)
	a.gesture.times(knobs[6], knobs[7])
	kind, base, drive := choice(knobs[0], 3), signal.Log2(knobs[3]), signal.Gain(knobs[8])
	for s, samples := range sides {
		a.over[s].Up(a.doubled[s][:], samples)
	}
	var out float32
	for i := range sides[0] {
		heard := center(sides, i)
		// over 60 dB up to full scale
		loud := a.next(heard)
		level := min(max(1+audible(loud)/10+a.sensitivity.Next(knobs[2]/60), 0), 1)
		swing := a.gesture.next(heard)
		if a.gesture.since == 0 {
			a.hard = 0
		}
		a.hard = max(a.hard, level)
		a.reach += 0.01 * (a.hard - a.reach)
		t := 0.25*level + (a.reach-0.25*level)*swing
		direction := a.direction.Next(knobs[1])
		in := a.in.Next(drive)
		if i%2 == 0 { // often enough
			out = 0.91 * restored(in, loud)
			a.filter.body = 0.5 + 0.2*direction
			low, span := a.base.Next(base), a.span.Next(knobs[4])
			up, down := min(low+t*span, a.most.Next(highest[kind])), min(low+span, a.rest.Next(rests[kind]))
			down -= min(t*span, max(down-low, 1))
			a.frequency = signal.Exp2(up + direction*(down-up))
			// at twice the rate, half the frequency
			a.filter.tune(0.5*a.frequency, knobs[5], kind)
		}
		for s := range sides {
			pair := a.doubled[s][2*i : 2*i+2]
			for j, v := range pair {
				pair[j] = out * signal.Tanh(a.filter.process(s, signal.Tanh(in*v)))
			}
		}
		a.wets[i] = a.wet.Next(knobs[9] / 100)
	}
	for s, samples := range sides {
		mixDown(&a.over[s], samples, a.doubled[s][:], a.wets[:])
	}
}
