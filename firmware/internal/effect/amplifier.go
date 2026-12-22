package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// amplifierCircuit is what tells one built-in amp from another.
type amplifierCircuit struct {
	tubes []amplifierTube // the last of them drives the power amp
	stack *stackParts     // the tone controls, or nil
	after int             // how many tubes come before them
	// the power amp: how fast its supply sags and recovers, in seconds, the
	// band of its transformer, and the resonance of the speaker, which it
	// hardly holds
	sag, recover float32
	low, high    float32
	resonance    float32
	voice        [3]float32 // what it makes of the lows, the mids and the highs, in dB
	trim         float32    // in dB, to be as loud as the guitar
	set          func(amplifier *amplifier, knobs []float32) amplifierSettings
}

// amplifierTube is a stage of an amp. It bends towards up where its grid conducts and
// towards down where it cuts off.
type amplifierTube struct {
	gain           float32
	low, high      float32 // Hz that its capacitors let through
	up, down       float32
	cathode, below float32 // how much its cathode takes back, and below which Hz
	charge         float32 // how fast the grid charges the capacitor before it, which chokes the tube
}

// amplifierSettings are the knobs, as the circuit feels them.
type amplifierSettings struct {
	gain, bright float32 // of the input, and of its highs above
	corner       float32 // Hz
	drive        float32 // of the power amp
	bias         float32 // how far off its middle it rests
	sag          float32
	depth        float32 // of the resonance
	level        float32 // dB
}

// amplifier plays a circuit: tubes with coupling capacitors between them,
// the tone stack, and a power amp whose supply sags, into the load of a
// speaker. Its curves run at four times the rate.
type amplifier struct {
	*amplifierCircuit
	ready              bool
	knobs              [12]float32
	front, back        [4]section // before the tubes and after the power amp, for those that aim them
	treble             signal.OnePole
	gain, bright       signal.Smooth
	over               signal.Quad
	stages             []tubeStage
	pots               [3]float32 // treble, mid, bass, from 0 to 1
	tone               toneStack
	power              powerAmplifier
	transformer, width signal.OnePole
	load               signal.StateVariable
	depth, level       signal.Smooth
	buffer             [4 * MaxFrames]float32
}

func newAmplifier(amplifierCircuit *amplifierCircuit) *amplifier {
	amplifier := &amplifier{amplifierCircuit: amplifierCircuit, tone: toneStack{parts: amplifierCircuit.stack}}
	for _, amplifierTube := range amplifierCircuit.tubes {
		amplifier.stages = append(amplifier.stages, tubeStage{amplifierTube: amplifierTube, low: onePole(amplifierTube.low), high: onePole(amplifierTube.high), below: onePole(amplifierTube.below),
			up: 1 / (amplifierTube.up * amplifierTube.up), down: 1 / (amplifierTube.down * amplifierTube.down), rootBefore: 1})
	}
	amplifier.power = powerAmplifier{rise: 1 / (amplifierCircuit.sag * Rate), fall: 1 / (amplifierCircuit.recover * Rate)}
	amplifier.transformer.Tune(amplifierCircuit.low)
	amplifier.width.Tune(amplifierCircuit.high)
	amplifier.load.Tune(amplifierCircuit.resonance, 1.2)
	return amplifier
}

// onePole is how far a filter of first order moves in a frame at four times the
// rate.
func onePole(frequency float32) float32 {
	return float32(1 - math.Exp(-2*math.Pi*float64(frequency)/(4*Rate)))
}

// equalizer turns the knobs of the tone stack, from 0 to 100. The power amp leans
// the same way, since a tone stack alone does little once the tubes after it
// clip. The pot of the bass turns in ratios.
func (a *amplifier) equalizer(bass, middle, treble float32) {
	a.pots = [3]float32{treble / 100, middle / 100, signal.Exp2(5 * (bass/100 - 1))}
	a.back[0].aim(signal.LowShelf, 200, 0.7071, a.voice[0]+0.18*(bass-50))
	a.back[1].aim(signal.Bell, 650, 0.6, a.voice[1]+0.14*(middle-50))
	a.back[2].aim(signal.HighShelf, 2200, 0.7071, a.voice[2]+0.12*(treble-50))
}

// presence leaves the highs of the power amp less in its hands.
func (a *amplifier) presence(decibels float32) {
	a.back[3].aim(signal.HighShelf, 3500, 0.7071, decibels)
}

func (a *amplifier) Process(samples, wanted []float32, _ *Context) {
	// the knobs glide, by the block, since what one adds here another takes away
	// there; the gains follow them by the frame
	knobs := a.knobs[:len(wanted)]
	for i, v := range wanted {
		if away := v - knobs[i]; a.ready && (away > 1e-3 || away < -1e-3) {
			knobs[i] += min(0.001*float32(len(samples)), 1) * away
		} else {
			knobs[i] = v
		}
	}
	amplifierSettings := a.set(a, knobs)
	level := signal.Gain(amplifierSettings.level + a.trim)
	if !a.ready {
		a.ready = true
		a.gain.Value, a.bright.Value, a.depth.Value, a.level.Value = amplifierSettings.gain, amplifierSettings.bright, amplifierSettings.depth, level
		a.power.drive.Value, a.power.bias.Value, a.power.sag.Value = amplifierSettings.drive, amplifierSettings.bias, amplifierSettings.sag
		a.power.settle()
	}
	runSections(&a.front, samples)
	a.treble.Tune(amplifierSettings.corner)
	buffer := a.buffer[:4*len(samples)]
	for i, v := range samples {
		_, high := a.treble.Process(v)
		samples[i] = v*a.gain.Next(amplifierSettings.gain) + high*a.bright.Next(amplifierSettings.bright)
	}
	a.over.Up(buffer, samples)
	for i := range a.stages {
		if i == a.after && a.stack != nil {
			a.tone.run(buffer, a.pots)
		}
		a.stages[i].run(buffer)
	}
	a.power.run(buffer, &amplifierSettings)
	a.over.Down(samples, buffer)
	a.transformer.HighPass(samples)
	a.width.LowPass(samples)
	for i, y := range samples {
		_, band, _ := a.load.Process(y)
		samples[i] = (y + a.depth.Next(amplifierSettings.depth)*band) * a.level.Next(level)
	}
	runSections(&a.back, samples)
}

// runSections runs a block through those that are aimed.
func runSections(all *[4]section, samples []float32) {
	var ready [4]*section
	count := 0
	for i := range all {
		if all[i].ready {
			ready[count] = &all[i]
			count++
		}
	}
	filtered(samples, ready[:count]...)
}

// tubeStage is a tube at work. Its curve is x/√(1+x²/k²), whose mean between two
// frames, which folds back fewer harmonics (see signal.SoftClip), needs only their
// two square roots.
type tubeStage struct {
	amplifierTube
	low, high, below   float32 // as parts of the way in a frame
	up, down           float32 // 1/k²
	grid, cathode      float32
	plate              float32
	before, rootBefore float32
	// the last four frames: the slow parts hear the tube that late, so that the
	// processor can work on several frames at once
	past [4]float32
}

func (s *tubeStage) run(buffer []float32) {
	grid, cathode, plate, before, rootBefore := s.grid, s.cathode, s.plate, s.before, s.rootBefore
	gain, back, charge, knee := s.gain, s.amplifierTube.cathode, s.charge*s.low, 0.4*s.amplifierTube.up
	low, high, below, up, down := s.low, s.high, s.below, s.up, s.down
	past1, past2, past3, past4 := s.past[0], s.past[1], s.past[2], s.past[3]
	for i, value := range buffer {
		value *= gain
		x := value - grid - back*cathode
		output, root := tubeCurve(x, before, rootBefore, up, down)
		before, rootBefore = x, root
		grid = (1-low)*grid + low*value + charge*max(past4-knee, 0)
		cathode = (1-below)*cathode + below*past4
		plate = (1-high)*plate + high*output
		buffer[i] = -plate
		past1, past2, past3, past4 = output, past1, past2, past3
	}
	s.grid, s.cathode, s.plate, s.before, s.rootBefore = grid, cathode, plate, before, rootBefore
	s.past = [4]float32{past1, past2, past3, past4}
}

// tubeCurve returns the mean of the curve since the last sample, and its root for
// the next frame.
func tubeCurve(sample, before, rootBefore, up, down float32) (mean, root float32) {
	bend := down
	if sample > 0 {
		bend = up
	}
	root = float32(math.Sqrt(float64(1 + bend*sample*sample)))
	if (sample > 0) == (before > 0) {
		return (sample + before) / (root + rootBefore), root
	}
	return (sample*sample/(root+1) - before*before/(rootBefore+1)) / (sample - before), root
}

// powerAmplifier is the pair of tubes that drives the speaker. Its supply falls as
// it works, and recovers.
type powerAmplifier struct {
	rise, fall         float32
	drive, bias, sag   signal.Smooth
	used               float32
	before, rootBefore float32
}

func (w *powerAmplifier) settle() {
	w.before = w.bias.Value
	_, w.rootBefore = tubeCurve(w.before, 0, 1, 1, 1)
}

func (w *powerAmplifier) run(buffer []float32, amplifierSettings *amplifierSettings) {
	before, rootBefore := w.before, w.rootBefore
	for i := 0; i+4 <= len(buffer); i += 4 {
		drive, bias := w.drive.Next(amplifierSettings.drive), w.bias.Next(amplifierSettings.bias)
		supply := 1 / (1 + w.sag.Next(amplifierSettings.sag)*w.used)
		rest := bias / float32(math.Sqrt(float64(1+bias*bias)))
		var sum float32
		for j := i; j < i+4; j++ {
			x := drive*buffer[j] + bias
			y, root := tubeCurve(x, before, rootBefore, 1, 1)
			before, rootBefore = x, root
			y -= rest
			sum += 0.25 * y * y
			buffer[j] = supply * y
		}
		if sum > w.used {
			w.used += w.rise * (sum - w.used)
		} else {
			w.used += w.fall * (sum - w.used)
		}
	}
	w.before, w.rootBefore = before, rootBefore
}

// taper turns a knob from 0 to 100 into a gain between two levels in dB.
func taper(value, least, most float32) float32 { return signal.Gain(between(value, least, most)) }

func between(value, least, most float32) float32 { return least + value/100*(most-least) }

// brightSwitch is the switch that lets the highs past the gain knob.
func brightSwitch(normal float32) Parameter {
	return switchKnob("bright", "Bright", normal, "off", "on")
}
