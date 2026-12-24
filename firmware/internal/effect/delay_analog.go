package effect

import (
	"math"

	board "github.com/jeonghyeon-net/stompi/firmware/internal/circuit"
	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	parameters := echoKnobs(340, 82, 50, cutKnobs(guitarLow, 5000,
		Parameter{Name: "drive", Title: "Level", Unit: "dB", Min: -13, Max: 20},
		sweepRate(0.1, 8, 0.95),
		percentKnob("depth", "Depth", 0, 55),
	)...)
	parameters[2].Max = 120                                // past 100 it sings on its own
	parameters[5].Max, parameters[5].OffMost = 5000, false // the chips have nothing above
	register(&Kind{Name: "analog", Title: "Analog Delay", Group: "delay",
		About: "Dark, thick repeats that sink into a warm haze, and overdrive at a high Level",
		New:   newAnalog, Parameters: parameters})
}

// analog is a pedal with two chips of 4096 buckets in a row between the halves of a compander.
// Its filters and gains are those of the circuit, in volts. The guitar that is heard beside the
// repeats goes through the same first amplifier, so Drive is for both.
type analog struct {
	rest
	eased    eased
	turned   [5]float32 // the knobs that the filters stand at
	goal, at float32    // frames of the delay
	clock    float32
	phase    float64 // of the sway
	bias     float32 // volts on the diode that sways the clock
	usual    float32 // its capacitor's mean, which goes to swayed as the bias does
	swayed   float32
	silent   int // frames since the last sound came in
	loud     float32

	chips       *board.Buckets
	press, open *board.Compander

	first, feed, join, last, low, high, block signal.Section
	before                                    [2]signal.Section
	behind                                    [3]signal.Section
	rails                                     [2]rail
	mixer                                     mixer
	restraint                                 restraint
	held                                      slide   // the gain that is left of the loop
	round                                     float32 // what the knob makes of a sound that goes round
	usually                                   float32 // the power of the repeats, over a round
	space                                     [3][span]float32
}

const (
	volts       = 1.25   // of a full scale
	buckets     = 4096   // that a sound passes in both chips: every second one is empty
	slowest     = 10e3   // hertz of the clock: 0.41 s, where its drawing ends. From there the chips get longer
	enough      = 0.7155 // the part of the feedback knob's resistor at which a sound just stays
	opens, shut = 0.509, 0.906
)

func newAnalog() Block {
	a := &analog{
		chips: board.NewBuckets(board.Chip{Stages: 2 * buckets, Gain: 1, Third: 0.006, Window: 2.45, Left: 0.235, Slowest: slowest},
			buckets/(longestDelay+0.2), buckets/0.34),
		press: board.NewCompander(shut, 3.4, 0.01),
		open:  board.NewCompander(opens, 6.2, 0.01),
	}
	a.open.Leak, a.held.now = 0.0063, 1
	a.block.Set(poles([3]float32{0, 1 / 294.1}, 294.1, 5e5))
	for i, curve := range []signal.Curve{
		poles([3]float32{0, 1 / 12.0, 0}, 12, 30672.7),
		pair(-1.3464, 11347.1, 19914.1),
	} {
		a.before[i].Set(curve)
	}
	for i, curve := range []signal.Curve{
		poles([3]float32{0, -1 / 38.6, 0}, 38.6, 47558.7),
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
	a.loud = 0
	time := max(noteTime(knobs[0], knobs[1], context), 0.02*Rate)
	for at := 0; at < len(samples); at += span {
		a.span(samples[at:min(at+span, len(samples))], a.eased.span(knobs), time)
	}
	a.update(a.loud, len(samples), 10*Rate)
}

func (a *analog) span(samples []float32, knobs *[12]float32, time float32) {
	clock, wet, back := a.space[0][:len(samples)], a.space[1][:len(samples)], a.space[2][:len(samples)]
	a.turn(knobs)
	a.sway(clock, knobs[7], turnedDepth(knobs[8]), time)

	a.chips.Roll(clock)
	a.chips.Play(wet)
	signal.Filter(wet, &a.behind[0], &a.behind[1], &a.behind[2])
	a.open.Expand(wet)
	copy(back, wet)
	signal.Filter(back, &a.feed)
	signal.Filter(wet, &a.last)

	came, stayed, in := float32(0), float32(0), float32(0)
	for i, v := range samples {
		if samples[i] = v * volts; !(v > -64 && v < 64) {
			samples[i] = 0 // no number, or no sound
		}
		in = max(in, samples[i], -samples[i])
	}
	if a.silent += len(samples); in > 0.002*volts {
		a.silent = 0
	}
	signal.Filter(samples, &a.first)
	a.rails[0].hold(samples)
	held := a.held
	for i, v := range samples {
		came += v * v
		back[i] = back[i]*held.next() - v
	}
	a.held = held
	signal.Filter(back, &a.join)
	for i, v := range samples {
		back[i] = 2 * (v + back[i])
	}
	a.rails[1].hold(back)
	signal.Filter(back, &a.low, &a.high, &a.block)
	a.press.Compress(back)
	signal.Filter(back, &a.before[0], &a.before[1])
	a.chips.Record(back)

	// The amplifier turns both upside down, which is made good here. The mix is the circuit's,
	// but as loud in the middle as at its ends.
	part := knobs[3] / 100
	gain := -1 / (volts * sqrt(part*part+(1-part)*(1-part)))
	a.mixer.to(gain*(1-part), gain*part, len(samples))
	dry, repeats, loud := a.mixer.dry, a.mixer.wet, a.loud
	for i, v := range wet {
		loud = max(loud, v, -v)
		stayed += v * v
		samples[i] = samples[i]*dry.next() + v*repeats.next()
	}
	a.mixer, a.loud = mixer{dry, repeats}, loud
	a.hold(came, stayed, in > 0.002*volts, len(samples))
}

// hold keeps repeats that pile up or sing about as loud as the guitar was, though the circuit
// itself is as loud as it can be, and lets them grow no more when nobody plays. They are held on
// their way back, once a round, so that nothing louder than what one hears is left in the chips.
func (a *analog) hold(came, stayed float32, playing bool, frames int) {
	piled := &a.restraint
	piled.follow(came, stayed, playing, frames)
	most := piled.most * piled.came
	if a.silent < Rate/20+int(a.at) { // what comes out is still of the playing
		a.usually += float32(frames) / max(a.at, 0.3*Rate) * (piled.stayed - a.usually)
	} else if a.round > 1 {
		most = min(most, a.usually/(a.round*a.round))
	}
	gain := float32(1)
	if piled.stayed > most {
		gain = sqrt(most / piled.stayed)
	}
	a.held.to(gain, frames)
}

// turn sets the filters that depend on knobs.
func (a *analog) turn(knobs *[12]float32) {
	gain := knobs[2] / 100
	if late := min(float32(a.silent)/(5*Rate)-1, 1); late > 0 {
		// down to a loss of 60 dB in 9 s, so that nothing rings on for ever
		gain = min(gain, 1.2+late*(0.75*signal.Exp2(-9.966*a.at/(9*Rate))-1.2))
	}
	now := [5]float32{gain, knobs[4], knobs[5], knobs[6], knobs[8]}
	if now == a.turned {
		return
	}
	first := a.turned == [5]float32{}
	a.turned = now
	set := func(section *signal.Section, curve signal.Curve) {
		if section.Move(curve, span); first {
			section.Set(curve)
		}
	}

	// below the end the repeats fade by themselves, and are held less and less
	most := min(gain, 1)
	most *= most
	most *= most
	a.round = max(1, 2*gain-1)
	a.restraint.most = 1.15 / (most * most * a.round)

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
	a.swayed = swayed(min(turnedDepth(knobs[8]), 1))
	low, high := signal.Curve{1}, signal.Curve{1}
	if knobs[4] > guitarLow+0.1 {
		low = signal.HighPass.At(knobs[4], 0.707, 0)
	}
	if knobs[5] < 4990 {
		high = signal.LowPass.At(knobs[5], 0.707, 0)
	}
	set(&a.low, low)
	set(&a.high, high)
}

// turnedDepth is how far the pedal's own knob is turned, which is at its end at 75. The first
// part of the way is slower, as an ear hears it.
func turnedDepth(percent float32) float32 {
	part := percent / 75
	return part * sqrt(sqrt(part))
}

// sway finds the clock of each frame. A turned Time takes some 100 ms, as a hand does, and
// never plays what is in the chips more than three times as fast as it went in.
func (a *analog) sway(clock []float32, rate, depth, time float32) {
	wider := max(1, 1+6.93*(depth-1)) // four times as far at the end
	depth = min(depth, 1)
	frames := float32(len(clock))
	if a.clock == 0 {
		a.goal, a.at, a.bias, a.usual = time, time, depth*1.605, a.swayed
		a.clock = buckets * Rate / time
	}
	half := 0.5 * float64(rate*frames/Rate)
	a.phase += half
	bias := depth * (1.605 + 0.845*signal.Triangle(float32(a.phase)+0.25))
	_, a.phase = math.Modf(a.phase + half)
	a.goal += 0.0004 * frames * (time - a.goal)
	a.at += min(max(0.0004*(a.goal-a.at), -1.1), 1.1) * frames
	// the resistance before the capacitor is most with the knob in the middle
	pace := frames / (Rate*2.2e-6*(7.5e3+100e3*depth*(1-depth)) + 0.5*frames)
	a.bias += pace * (bias - a.bias)
	a.usual += pace * (a.swayed - a.usual)
	swayed := a.usual + wider*(capacitor(a.bias)-a.usual)
	to := buckets * Rate / a.at * a.usual / swayed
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

// swayed is its mean over a whole sway, after Gauss.
func swayed(depth float32) float32 {
	return (5*capacitor(0.95047*depth) + 8*capacitor(1.605*depth) + 5*capacitor(2.25953*depth)) / 18
}

// rail holds a sound within the volts that an amplifier gives. What it cuts off is its mean on
// the way from frame to frame, which folds less back.
type rail struct{ last, was float32 }

func (r *rail) hold(samples []float32) {
	const most = 6.3
	last, was, square := r.last, r.was, float32(most*most)
	for i, v := range samples {
		if v*v < square && was == 0 {
			last = v
			continue
		}
		beyond := v - max(-most, min(v, most))
		area, way := 0.5*beyond*beyond, v-last
		if area != was {
			beyond = (area - was) / way
		}
		last, was = v, area
		samples[i] = v - beyond
	}
	r.last, r.was = last, was
}
