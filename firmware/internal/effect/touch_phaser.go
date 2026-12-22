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
			timeKnob("release", "Release", 30, 3000, 140),
			switchKnob("stages", "Stages", 1, "4", "6", "8"),
			{Name: "feedback", Title: "Feedback", Unit: "%", Min: -95, Max: 95, Default: 50},
			{Name: "mix", Title: "Mix", Unit: "%", Max: 50, Default: 50},
		}})
}

// touchPhaser is a phaser whose notches climb each time a string is picked, the
// harder the farther, and fall most of the way back while it still rings. Each side
// keeps its place in the picture, since both are heard as one.
type touchPhaser struct {
	follower
	picks         picks
	onsets        int
	struck, swept float32
	level         slide
	knobs         eased
	sides         [2]sweeping
}

// touchWindow is how many octaves of amplitude lie between the softest and the
// hardest picking.
const touchWindow = 4

func newTouchPhaser() *touchPhaser {
	return &touchPhaser{follower: newFollower(), sides: [2]sweeping{newSweeping(6), newSweeping(6)}}
}

func (t *touchPhaser) ProcessStereo(left, right, knobs []float32, _ *Context) {
	t.times(knobs[3], knobs[4])
	for len(left) > 0 {
		count := min(len(left), span)
		rise, fall := settle(1000/(knobs[3]*Rate), count), settle(1000/(knobs[4]*Rate), count)
		smoothed := t.knobs.span(knobs)
		sensitivity := 9 * signal.Exp2(smoothed[0]/6.0206)
		var loud float32
		for i, v := range left[:count] {
			in := 0.5 * (v + right[i])
			loud = t.follower.next(in)
			t.picks.next(in)
		}
		if t.onsets != t.picks.onsets {
			t.onsets, t.struck = t.picks.onsets, 1
		}
		t.struck -= fall * t.struck
		t.swept += rise * (t.struck - t.swept)
		hard := min(max(1+signal.Log2(sensitivity*loud)/touchWindow, 0), 1)
		octave := signal.Log2(smoothed[2]) + smoothed[1]*hard*(0.2+0.8*t.swept)
		// notches far above the notes, or a high feedback, make them louder
		feedback := smoothed[6] * smoothed[6] / 10000
		t.level.to((1-0.45*feedback*feedback)/(1+0.3*max(signal.Log2(smoothed[2]/800), 0)), count)
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			t.sides[s].aim(octave, smoothed[6]/100, smoothed[7]/100, count)
			t.sides[s].stages.set(4 + 2*knobs[5])
			t.sides[s].process(samples)
		}
		other := right[:count]
		for i, v := range left[:count] {
			level := t.level.next()
			left[i], other[i] = level*v, level*other[i]
		}
		left, right = left[count:], right[count:]
	}
}
