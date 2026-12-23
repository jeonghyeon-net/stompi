package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	parameters := echoKnobs(140, 45, 58,
		percentKnob("density", "Density", 5, 75),
		switchKnob("pitch", "Pitch", 1, "as played", "octaves", "octaves and fifths", "low and high"),
		Parameter{Name: "size", Title: "Drop size", Unit: "ms", Min: 30, Max: 600, Default: 160, Log: true},
		percentKnob("scatter", "Scatter", 0, 40),
		Parameter{Name: "high", Title: "High cut", Unit: "Hz", Min: 600, Max: 12000, Default: 9000, Log: true},
	)
	parameters[0].Title, parameters[0].Min, parameters[0].Max = "Step", 50, 1000
	register(&Kind{Name: "raindrops", Title: "Raindrop Delay", Group: "delay",
		About: "Plucked drops of your notes that fall all around, in time",
		New:   func() Block { return wide(newRaindrops()) }, Parameters: parameters})
}

// raindrops plucks short pieces out of the last two seconds. At each step of the
// beat a drop may fall or not, at a pitch and a place on the stage by chance. Three
// steps later it comes back from the other side. A stroke is plucked again and again: the
// first time at once, and then for longer the more the rain scatters.
type raindrops struct {
	echo
	line     *signal.Delay
	thin     signal.StateVariable
	fold     [2]signal.StateVariable
	high     [2]signal.StateVariable
	most     tuned
	drops    [8]drop
	ripples  [2]*signal.Delay
	ripple   reel
	turn     int
	wait     float32
	chance   drift
	strokes  strokes
	onsets   int
	struck   [4]float32 // frames since the last strokes
	fresh    bool       // whether the last one has not dropped yet
	loud     signal.Smooth
	splashes int // steps since the last drop
}

type drop struct {
	grain
	left, right float32
}

// next plays a drop: struck in 4 ms, and then it dies away.
func (d *drop) next(line *signal.Delay) float32 {
	if d.phase >= 1 || d.step == 0 {
		return 0
	}
	rest := 1 - d.phase
	v := ago(line, d.ago) * curve(min(d.phase/(d.step*0.004*Rate), 1)) * rest * rest * rest
	d.ago += d.speed
	d.phase += d.step
	return v
}

// dropPitches are the pitches to choose from, those named more often fall more often.
var dropPitches = [4][4]float32{{1, 1, 1, 1}, {2, 2, 4, 1}, {3, 1.5, 3, 2}, {0.5, 0.5, 2, 4}}

func newRaindrops() *raindrops {
	rain := &raindrops{line: newLine(1), ripples: [2]*signal.Delay{newLine(1.3), newLine(1.3)},
		chance: drift{seed: 1234567}, strokes: newStrokes()}
	for i := range rain.struck {
		rain.struck[i] = 9 * Rate
	}
	rain.thin.Tune(180, 0.7)
	rain.fold[0].Tune(6500, 0.54)
	rain.fold[1].Tune(6500, 1.31)
	return rain
}

func (r *raindrops) ProcessStereo(left, right, knobs []float32, context *Context) {
	if r.asleep(left, right, knobs, context) {
		return
	}
	for i := range r.high {
		r.high[i].Tune(r.most.next(knobs[8]), 0.7)
	}
	density := knobs[4] / 100
	// how many drops sound at once
	many := min(density*knobs[6]*Rate/1000/r.time, float32(len(r.drops)))
	loud := 3.6 * signal.Exp2(-0.35*signal.Log2(max(many, 0.15)))
	for i := range left {
		for n := range r.struck {
			r.struck[n]++
		}
		if r.strokes.next(0.5 * (left[i] + right[i])); r.onsets != r.strokes.onsets {
			r.onsets, r.fresh = r.strokes.onsets, true
			copy(r.struck[1:], r.struck[:])
			r.struck[0] = 0.012 * Rate // it takes some time to notice
			r.wait = min(r.wait, 0.14*Rate)
		}
		if r.wait--; r.wait <= 0 {
			r.wait += r.time
			// it never rains less than one drop in so many steps
			if r.splashes++; r.fresh || r.chance.random() < density || float32(r.splashes) > 1/density {
				r.splashes = 0
				r.fall(knobs)
			}
		}
		var wetLeft, wetRight float32
		for d := range r.drops {
			drop := &r.drops[d]
			v := drop.next(r.line)
			wetLeft += drop.left * v
			wetRight += drop.right * v
		}
		at, back := r.ripple.next(3*r.time, 0.4), r.back()
		wetLeft += back * ago(r.ripples[1], at)
		wetRight += back * ago(r.ripples[0], at)
		r.ripples[0].Write(wetLeft)
		r.ripples[1].Write(wetRight)
		_, _, s := r.thin.Process(0.5 * (left[i] + right[i]))
		s, _, _ = r.fold[0].Process(s)
		s, _, _ = r.fold[1].Process(s)
		r.line.Write(s)
		gain := r.loud.Next(loud)
		wetLeft, _, _ = r.high[0].Process(gain * wetLeft)
		wetRight, _, _ = r.high[1].Process(gain * wetRight)
		const most = 0.5 // where many fall on one spot
		left[i], right[i] = r.mixStereo(left[i], right[i], most*signal.Tanh(wetLeft/most), most*signal.Tanh(wetRight/most))
	}
	r.update(len(left))
}

// fall starts a drop in place of the oldest.
func (r *raindrops) fall(knobs []float32) {
	pitch := dropPitches[choice(knobs[5], 4)][int(4*r.chance.random())&3]
	length, scatter := knobs[6]*Rate/1000, knobs[7]/100
	// what a drop plays faster must have been played already, but for its faint end
	ahead := max(pitch-1, 0) * length
	if r.fresh {
		pitch, ahead, r.fresh = min(pitch, 2), 0, false
	}
	// whole steps back, so that what was in time stays there
	from := (1+float32(int(scatter*r.chance.random()*2*Rate/r.time)))*r.time + ahead
	// a stroke of late is better than what only rings
	if at := r.struck[int(4*scatter*r.chance.random())]; at > 0.6*ahead && at < (0.5+1.5*scatter)*Rate {
		from = at
	}
	place := r.chance.random()
	r.drops[r.turn] = drop{
		grain: grain{ago: min(from, 2.6*Rate), speed: 1 - pitch, step: 1 / length},
		left:  float32(math.Sqrt(float64(1 - place))), right: float32(math.Sqrt(float64(place))),
	}
	r.turn = (r.turn + 1) % len(r.drops)
}
