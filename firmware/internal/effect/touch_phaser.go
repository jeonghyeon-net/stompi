package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "touch-phaser", Title: "Touch Phaser", Group: "modulation",
		About: "Your picking sweeps it, not a clock",
		New:   func() Block { return wide(newTouchPhaser()) },
		Parameters: []Parameter{
			{Name: "sensitivity", Title: "Sensitivity", Unit: "dB", Min: -15, Max: 15},
			{Name: "sweep", Title: "Sweep", Unit: "octaves", Min: -5, Max: 5, Default: 4.5},
			frequencyKnob("frequency", "Frequency", 80, 3000, 320),
			timeKnob("attack", "Attack", 1, 700, 12),
			timeKnob("release", "Release", 30, 3000, 220),
			switchKnob("stages", "Stages", 1, "4", "6", "8"),
			{Name: "feedback", Title: "Feedback", Unit: "%", Min: -95, Max: 95, Default: 85},
			{Name: "mix", Title: "Mix", Unit: "%", Max: 50, Default: 50},
		}})
}

// touchPhaser is a phaser whose notches climb each time a string is picked, the
// harder the farther, and fall most of the way back while it still rings. Each side
// keeps its place in the picture, since both are heard as one.
type touchPhaser struct {
	follower
	strokes       strokes
	onsets        int
	struck, swept float32
	level         slide
	lows          [2][span]float32
	knobs         eased
	split         [2]signal.StateVariable
	sides         [2]sweeping
}

func newTouchPhaser() *touchPhaser {
	phaser := &touchPhaser{follower: newFollower(), strokes: newStrokes(), sides: [2]sweeping{newSweeping(6), newSweeping(6)}}
	for s := range phaser.split {
		phaser.split[s].Tune(180, 0.5)
	}
	return phaser
}

func (t *touchPhaser) ProcessStereo(left, right, knobs []float32, _ *Context) {
	t.times(knobs[3], knobs[4])
	for len(left) > 0 {
		count := min(len(left), span)
		rise, fall := settle(1000/(knobs[3]*Rate), count), settle(1000/(knobs[4]*Rate), count)
		smoothed := t.knobs.span(knobs)
		sensitivity := 30 * signal.Exp2(smoothed[0]/6.0206)
		var loud float32
		for i, v := range left[:count] {
			in := 0.5 * (v + right[i])
			loud = t.next(in)
			t.strokes.next(in)
		}
		if t.onsets != t.strokes.onsets {
			t.onsets, t.struck = t.strokes.onsets, 1
		}
		t.struck -= fall * t.struck
		t.swept += rise * (t.struck - t.swept)
		hard := sensitivity * loud / (1 + sensitivity*loud)
		octave := signal.Log2(smoothed[2]) + smoothed[1]*hard*(0.2+0.8*t.swept)
		// notches far above the notes, or a high feedback, make them louder
		feedback := smoothed[6] * smoothed[6] / 10000
		level := (1.15 - 0.3*feedback*feedback) / (1 + 0.3*max(signal.Log2(smoothed[2]/800), 0))
		t.level.to(blend(1, level, smoothed[7]/50), count)
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			t.sides[s].aim(octave, smoothed[6]/100, smoothed[7]/100, count)
			t.sides[s].stages.set(4 + 2*knobs[5])
			// the lowest notes stay as they are
			lows := t.lows[s][:count]
			for i, v := range samples {
				low, _, high := t.split[s].Process(v)
				lows[i], samples[i] = low, -high
			}
			t.sides[s].process(samples)
		}
		other := right[:count]
		first, second := t.lows[0][:count], t.lows[1][:count]
		for i, v := range left[:count] {
			level := t.level.next()
			left[i], other[i] = first[i]+level*v, second[i]+level*other[i]
		}
		left, right = left[count:], right[count:]
	}
}
