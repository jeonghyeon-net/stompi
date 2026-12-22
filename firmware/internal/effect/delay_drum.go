package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	parameters := echoKnobs(300, 58, 32,
		switchKnob("mode", "Mode", 1, "repeat", "swell"),
		percentKnob("first", "Head 1", 0, 55),
		percentKnob("second", "Head 2", 0, 35),
		percentKnob("third", "Head 3", 0, 65),
		percentKnob("fourth", "Head 4", 0, 85),
		Parameter{Name: "tone", Title: "Tone", Min: -100, Max: 100, Unit: "%"},
	)
	parameters[0].Min, parameters[0].Max, parameters[2].Title = 100, 1200, "Swell"
	register(&Kind{Name: "drum-echo", Title: "Drum Echo", Group: "delay",
		About: "Four heads around a magnetic drum, from a gallop to a swell",
		New:   func() Block { return wide(newDrumEcho()) }, Parameters: parameters})
}

// drumEcho records on the rim of a magnetic drum, past four heads a quarter of its
// time apart. The last head feeds the drum again; to swell, the others that play smear
// what it feeds, and the echoes pile up into a haze that keeps the beat. Each of them
// is an allpass, so that all notes die away alike. The drum is heavy and runs evenly.
// Its heads are small and lose lows with every turn.
type drumEcho struct {
	echo
	line         *signal.Delay
	reel         reel
	turn         signal.Oscillator
	play         [4]signal.Smooth
	haze         [3]*signal.Delay
	smear        [3]signal.Smooth
	preamplifier preamplifier
	loop         cuts
	split        [2]signal.OnePole
	tone         [2]signal.Smooth
}

// drumHeads are where the heads touch the drum, as parts of the time: nobody mounts
// them so evenly that the same few notes boom at all of them.
var drumHeads = [4]float32{0.2541, 0.4963, 0.7527, 1}

// drumPlaces are where the heads stand, from 0 on the left to 1 on the right.
var drumPlaces = [4]float32{0.25, 0.75, 0.35, 0.6}

// drumHaze is how much each of the first heads takes again of what it gave.
var drumHaze = [3]float32{0.65, -0.6, 0.55}

func newDrumEcho() *drumEcho {
	drum := &drumEcho{line: newLine(1), preamplifier: newPreamplifier(0.3)}
	for i := range drum.haze {
		drum.haze[i] = newLine(0.3)
	}
	for i := range drum.split {
		drum.split[i].Tune(900)
		drum.tone[i].Value = 1
	}
	return drum
}

func (d *drumEcho) ProcessStereo(left, right, knobs []float32, context *Context) {
	if d.asleep(left, right, knobs, context) {
		return
	}
	d.loop.tune(140, 5500)
	var both [MaxFrames]float32
	for i := range left {
		both[i] = 0.5 * (left[i] + right[i])
	}
	driven := d.preamplifier.drive(both[:len(left)], 1.6)
	var play [4]float32
	for i := range play {
		play[i] = 1.4 * float32(math.Pow(float64(knobs[5+i]/100), 1.4))
	}
	const loud = 1.6
	var smear [3]float32
	if choice(knobs[4], 2) == 1 {
		d.gain = float32(math.Pow(float64(d.gain), 1.4)) // the way round is longer
		for i := range smear {
			smear[i] = min(knobs[5+i]/25, 1)
		}
	}
	low, high := signal.Gain(-0.09*knobs[9]), signal.Gain(0.12*knobs[9])
	for i := range left {
		at, turn := d.reel.next(d.time, 0.4), d.turn.Next(1.4)
		var wetLeft, wetRight, loop float32
		for h := range play {
			// the drum is not quite round, so no note booms at all heads for long
			v := ago(d.line, at*drumHeads[h]+0.0003*Rate*(1+signal.Sine(turn+0.27*float32(h))))
			if h == 3 {
				loop = v
			}
			v *= d.play[h].Next(loud * play[h])
			wetRight += drumPlaces[h] * v
			wetLeft += (1 - drumPlaces[h]) * v
		}
		for h, line := range d.haze {
			gain := drumHaze[h]
			past := ago(line, at*drumHeads[h])
			v := loop + gain*past
			line.Write(v)
			loop = blend(loop, past-gain*v, d.smear[h].Next(smear[h]))
		}
		d.line.Write(signal.Tanh(d.loop.cut(driven[i] + 1.02*d.back()*loop)))
		toneLow, toneHigh := d.tone[0].Next(low), d.tone[1].Next(high)
		below, above := d.split[0].Process(wetLeft)
		wetLeft = toneLow*below + toneHigh*above
		below, above = d.split[1].Process(wetRight)
		wetRight = toneLow*below + toneHigh*above
		left[i], right[i] = d.mixStereo(left[i], right[i], wetLeft, wetRight)
	}
	d.update(len(left))
}
