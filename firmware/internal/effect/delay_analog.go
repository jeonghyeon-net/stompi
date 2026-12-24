package effect

import (
	"math"
	"slices"

	board "github.com/jeonghyeon-net/stompi/firmware/internal/circuit"
	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	parameters := echoKnobs(340, 82, 50, cutKnobs(20, 5000,
		Parameter{Name: "drive", Title: "Drive", Unit: "dB", Min: -13, Max: 20, Default: 6},
		sweepRate(0.1, 8, 0.95),
		percentKnob("depth", "Depth", 0, 50),
	)...)
	parameters[2].Max = 120 // past 100 it sings on its own
	parameters[5].Max = 5000
	register(&Kind{Name: "analog", Title: "Analog Delay", Group: "delay",
		About: "Dark, thick repeats that sink into a warm haze",
		New:   newAnalog, Parameters: parameters})
}

// analog is a pedal with two chips of 4096 buckets in a row between the halves of a compander.
// Its filters and gains are those of the circuit, in volts. The guitar that is heard beside the
// repeats goes through the same first amplifier, so Drive is for both.
type analog struct {
	rest
	eased      eased
	turned     [4]float32 // the knobs that the filters stand at
	goal, at   float32    // frames of the delay
	clock      float32
	oscillator oscillator
	bias       float32 // volts on the diode that sways the clock
	usual      float32 // its capacitor's mean
	silent     int     // frames since the last sound came in
	loud       float32

	chips       *board.Buckets
	press, open *board.Compander

	first, feed, join, last, low, high signal.Section
	block                              signal.OnePole
	before                             [2]signal.Section
	behind                             [3]signal.Section
	rails                              [3]rail
}

const (
	volts       = 1.25   // of a full scale
	buckets     = 4096   // that a sound passes in both chips: every second one is empty
	slowest     = 7447.0 // hertz of the clock: 0.55 s, where the pedal ends. From there the chips get longer
	enough      = 0.7155 // the part of the feedback knob's resistor at which a sound just stays
	leak        = 0.0062 // volts that a resistor beside the expander's capacitor takes from its level
	opens, shut = 0.509, 0.906
)

func newAnalog() Block {
	a := &analog{
		chips: board.NewBuckets(board.Chip{Stages: 2 * buckets, Gain: 1, Third: 0.006, Window: 2.45, Left: 0.26, Slowest: slowest},
			buckets/(longestDelay+0.2), buckets/0.34),
		press: board.NewCompander(shut, 3.4, 0.01),
		open:  board.NewCompander(opens, 6.2, 0.01),
	}
	a.block.Tune(294.1 / (2 * math.Pi))
	for i, curve := range []signal.Curve{
		poles([3]float32{0, 1 / 12.0, 0}, 12, 30672.7),
		pair(-1.3464, 11347.1, 19914.1),
	} {
		a.before[i].Set(curve)
	}
	for i, curve := range []signal.Curve{
		poles([3]float32{0, 1 / 31.9, 0}, 31.9, 47558.7),
		pair(1/1.345, 7335, 21961.6),
		pair(1, 19032.7, 13485.1),
	} {
		a.behind[i].Set(curve)
	}
	a.last.Set(poles([3]float32{-0.75, -0.75 / 25252.5, 0}, 13570.2, 68921.4))
	return a
}

// poles is a circuit with two poles, in radians a second, over a polynomial.
func poles(above [3]float32, one, other float32) signal.Curve {
	return signal.Ratio(above, [3]float32{1, 1/one + 1/other, 1 / one / other})
}

// pair is a low pass with a pair of poles.
func pair(gain, damping, turn float32) signal.Curve {
	size := damping*damping + turn*turn
	return signal.Ratio([3]float32{gain}, [3]float32{1, 2 * damping / size, 1 / size})
}

func (a *analog) Process(samples, knobs []float32, context *Context) {
	if a.asleep(samples) {
		return
	}
	if a.silent += len(samples); a.in > 0.002 {
		a.silent = 0
	}
	a.loud = 0
	time := max(noteTime(knobs[0], knobs[1], context), 0.02*Rate)
	for part := range slices.Chunk(samples, span) {
		a.span(part, a.eased.span(knobs), time)
	}
	a.update(a.loud, len(samples), 10*Rate)
}

func (a *analog) span(samples []float32, knobs *[12]float32, time float32) {
	var space [3][span]float32
	clock, wet, back := space[0][:len(samples)], space[1][:len(samples)], space[2][:len(samples)]
	a.turn(knobs)
	a.sway(clock, knobs[7], knobs[8]/100, time)

	a.chips.Roll(clock)
	a.chips.Play(wet)
	signal.Filter(wet, &a.behind[0], &a.behind[1], &a.behind[2])
	copy(back, wet)
	a.open.Expand(wet)
	for i, v := range back {
		wet[i] = v*(leak/opens) - wet[i]
	}
	signal.Filter(wet, &a.low, &a.high)
	copy(back, wet)
	signal.Filter(back, &a.feed)
	signal.Filter(wet, &a.last)
	a.rails[0].hold(wet)

	for i, v := range samples {
		samples[i] = v * volts
	}
	signal.Filter(samples, &a.first)
	a.rails[1].hold(samples)
	for i, v := range samples {
		back[i] -= v
	}
	signal.Filter(back, &a.join)
	for i, v := range samples {
		back[i] = 2 * (v + back[i])
	}
	a.rails[2].hold(back)
	a.block.HighPass(back)
	a.press.Compress(back)
	signal.Filter(back, &a.before[0], &a.before[1])
	a.chips.Record(back)

	// The amplifier turns both upside down, which is made good here.
	part := knobs[3] / 100
	for i, v := range wet {
		a.loud = max(a.loud, v, -v)
		samples[i] = (-1 / volts) * (samples[i] + part*(v-samples[i]))
	}
}

// turn sets the filters that depend on knobs.
func (a *analog) turn(knobs *[12]float32) {
	gain := knobs[2] / 100
	if late := min(float32(a.silent)/(5*Rate)-1, 1); late > 0 {
		// down to a loss of 60 dB in 10 s, so that nothing rings on for ever
		gain = min(gain, 1.2+late*(0.75*signal.Exp2(-9.966*a.at/(10*Rate))-1.2))
	}
	now := [4]float32{gain, knobs[4], knobs[5], knobs[6]}
	if now == a.turned {
		return
	}
	set := func(section *signal.Section, curve signal.Curve) { section.Move(curve, span) }
	if a.turned == [4]float32{} {
		set = (*signal.Section).Set
	}
	a.turned = now

	part := enough * min(gain, 1)
	if gain > 1 {
		part += (1 - enough) * (gain - 1) / 0.2
	}
	const across, into, down, bright = 0.47e-6, 22e-9, 47e-9, 1.2e-9 // farads
	source := 100e3 + part*(1-part)*10e3
	set(&a.feed, signal.Ratio([3]float32{0, part * across * 10e3}, [3]float32{1, across*11e3 + down*10e3, across * 1e3 * down * 10e3}))
	set(&a.join, signal.Ratio([3]float32{0, into * 100e3}, [3]float32{1, into*(100e3+source) + bright*100e3, bright * 100e3 * into * source}))

	level := signal.Gain(knobs[6])
	small := 27e-12 * 100e3 * level
	set(&a.first, signal.Ratio([3]float32{0, -0.01 * level}, [3]float32{1, 0.01 + small, 0.01 * small}))
	set(&a.low, signal.HighPass.At(passing(knobs[4], 20), 0.707, 0))
	set(&a.high, signal.LowPass.At(passing(knobs[5], 5000), 0.707, 0))
}

// sway finds the clock of each frame. A turned Time takes some 100 ms, as a hand does, and
// never plays what is in the chips more than three times as fast as it went in.
func (a *analog) sway(clock []float32, rate, depth, time float32) {
	bias := depth * (1.605 + 0.845*signal.Triangle(a.oscillator.span(rate, len(clock))+0.25))
	if a.clock == 0 {
		a.goal, a.at, a.bias, a.usual = time, time, depth*1.605, swayed(depth)
		a.clock = buckets * Rate / time
	}
	frames := float32(len(clock))
	a.goal += 0.0004 * frames * (time - a.goal)
	a.at += min(max(0.0004*(a.goal-a.at), -1.1), 1.1) * frames
	// the resistance before the capacitor is most with the knob in the middle
	pace := frames / Rate / (2.2e-6 * (7.5e3 + 100e3*depth*(1-depth)))
	a.bias += pace * (bias - a.bias)
	a.usual += pace * (swayed(depth) - a.usual)
	to := buckets * Rate / a.at * a.usual / capacitor(a.bias)
	step := (to - a.clock) / frames
	for i := range clock {
		a.clock += step
		clock[i] = a.clock
	}
}

// capacitor is what the clock is tuned by, in picofarads: a diode changes a small part of it.
func capacitor(bias float32) float32 {
	diode := 34.6 * signal.Exp2(-0.461*signal.Log2(1+bias/0.627))
	return 250 + diode/(1+diode/500)
}

// swayed is its mean over a whole sway.
func swayed(depth float32) float32 {
	return (capacitor(0.76*depth) + 4*capacitor(1.605*depth) + capacitor(2.45*depth)) / 6
}

// rail holds a sound within the volts that an amplifier gives. What it cuts off is its mean on
// the way from frame to frame, which folds less back.
type rail struct{ last, was float32 }

func (r *rail) hold(samples []float32) {
	const most = 6.3
	for i, v := range samples {
		beyond := v - max(-most, min(v, most))
		area, way := 0.5*beyond*beyond, v-r.last
		if area != r.was {
			beyond = (area - r.was) / way
		}
		r.last, r.was = v, area
		samples[i] = v - beyond
	}
}
