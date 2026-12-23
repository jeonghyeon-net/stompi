package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	parameters := echoKnobs(560, 45, 63,
		switchKnob("mode", "Mode", 0, "repeat", "swell"),
		percentKnob("first", "Head 1", 0, 40),
		percentKnob("second", "Head 2", 0, 0),
		percentKnob("third", "Head 3", 0, 44),
		percentKnob("fourth", "Head 4", 0, 32),
		Parameter{Name: "tone", Title: "Tone", Min: -100, Max: 100, Unit: "%"},
	)
	parameters[0].Min, parameters[0].Max, parameters[2].Title = 100, 1200, "Swell"
	register(&Kind{Name: "drum-echo", Title: "Drum Echo", Group: "delay",
		About: "Hollow echoes that gallop past four heads on a magnetic drum",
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
	colors       [4]signal.StateVariable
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

// drumColors are what the heads hear best, in Hz: no two are ground alike.
var drumColors = [4]float32{2600, 380, 1400, 700}

// drumPlaces are where the heads stand, from 0 on the left to 1 on the right.
var drumPlaces = [4]float32{0.38, 0.62, 0.38, 0.62}

// drumHaze is how much each of the first heads takes again of what it gave.
var drumHaze = [3]float32{0.66, -0.6, 0.55}

func newDrumEcho() *drumEcho {
	drum := &drumEcho{line: newLine(1), preamplifier: newPreamplifier(0.3)}
	drum.allowed = 0.65
	for i, frequency := range drumColors {
		drum.colors[i].Tune(frequency, 4)
	}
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
	d.loop.tune(260, 5000)
	var both [MaxFrames]float32
	for i := range left {
		both[i] = 0.5 * (left[i] + right[i])
	}
	driven := d.preamplifier.drive(both[:len(left)], 1.6)
	var play [4]float32
	for i := range play {
		play[i] = 3.7 * float32(math.Pow(float64(knobs[5+i]/100), 1.4))
	}
	// more of one is less of the others once they are loud together
	loud := 2.6 / sqrt(max(play[0]*play[0]+play[1]*play[1]+play[2]*play[2]+play[3]*play[3], 2))
	var smear [3]float32
	if choice(knobs[4], 2) == 1 {
		d.gain = float32(math.Pow(float64(d.gain), 0.5)) // the way round is longer
		for i := range smear {
			smear[i] = min(knobs[5+i]/25, 1)
		}
	}
	bent := max(knobs[9], -knobs[9])
	low, high := signal.Gain(-0.09*knobs[9]-0.05*bent), signal.Gain(0.12*knobs[9]-0.05*bent)
	for i := range left {
		at, turn := d.reel.next(d.time, 0.4), d.turn.Next(1.4)
		var wetLeft, wetRight, loop float32
		for h := range play {
			// the drum is not quite round, so no note booms at all heads for long
			v := ago(d.line, at*drumHeads[h]+0.0003*Rate*(1+signal.Sine(turn+0.27*float32(h))))
			if h == 3 {
				loop = v
			}
			_, band, _ := d.colors[h].Process(v)
			v = (0.05*v + 0.98*band) * d.play[h].Next(loud*play[h])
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
