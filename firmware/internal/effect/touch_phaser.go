package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "touch-phaser", Title: "Touch Phaser", Group: "modulation",
		About: "Your picking sweeps it, not a clock",
		New:   func() Block { return wide(newTouchPhaser()) },
		Parameters: []Parameter{
			{Name: "sensitivity", Title: "Sensitivity", Unit: "dB", Min: -24, Max: 24},
			{Name: "sweep", Title: "Sweep", Unit: "octaves", Min: -5, Max: 5, Default: 4},
			frequencyKnob("frequency", "Frequency", 80, 3000, 260),
			timeKnob("attack", "Attack", 1, 500, 12),
			timeKnob("release", "Release", 30, 3000, 350),
			switchKnob("stages", "Stages", 1, "4", "6", "8"),
			{Name: "feedback", Title: "Feedback", Unit: "%", Min: -95, Max: 95, Default: 50},
			{Name: "mix", Title: "Mix", Unit: "%", Max: 50, Default: 42},
		}})
}

// touchPhaser is a phaser whose notches climb as a string is picked and fall as
// it dies away. Each side keeps its place in the picture, since both are heard
// as one.
type touchPhaser struct {
	follower
	knobs eased
	sides [2]sweeping
}

func newTouchPhaser() *touchPhaser {
	return &touchPhaser{follower: newFollower(), sides: [2]sweeping{newSweeping(6), newSweeping(6)}}
}

func (t *touchPhaser) ProcessStereo(left, right, knobs []float32, _ *Context) {
	t.times(knobs[3], knobs[4])
	for len(left) > 0 {
		count := min(len(left), span)
		smoothed := t.knobs.span(knobs)
		sensitivity := 3 * signal.Exp2(smoothed[0]/6.0206)
		var loud float32
		for i, v := range left[:count] {
			loud = t.follower.next(0.5 * (v + right[i]))
		}
		octave := signal.Log2(smoothed[2]) + smoothed[1]*opened(sensitivity*loud)
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			t.sides[s].aim(octave, smoothed[6]/100, smoothed[7]/100, count)
			t.sides[s].stages.set(4 + 2*knobs[5])
			t.sides[s].process(samples)
		}
		left, right = left[count:], right[count:]
	}
}
