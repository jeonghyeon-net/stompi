package effect

import (
	"cmp"
	"math"
	"math/cmplx"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// amplifierCircuit is what tells one built-in amp from another.
type amplifierCircuit struct {
	tubes []amplifierTube // the last of them drives the power amp
	stack *stackParts     // the tone controls, or nil
	after int             // how many tubes come before them
	// the power amp: how fast its supply sags, recovers, and swells back while a
	// note rings, in seconds, the band of its transformer, and the resonance of
	// the speaker, which it hardly holds
	sag, recover float32
	swell        float32
	low, high    float32
	resonance    float32
	voice        [3]float32       // what it makes of the lows, the middles and the highs, in dB
	middle       float32          // Hz of the middles
	face         [4]amplifierBell // what no knob takes from it
	clean        bool             // whether what the filters before the tubes add comes out in full
	trim         float32          // in dB, to be as loud as the guitar
	set          func(amplifier *amplifier, knobs []float32) amplifierSettings
}

// amplifierBell is a bell of the face of an amp.
type amplifierBell struct{ frequency, quality, gain float32 }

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
	sag          float32 // at most, as a part of the supply
	gap          float32 // how much its tubes leave out as they take turns
	depth        float32 // of the resonance
	level        float32 // dB
}

// amplifier plays a circuit: tubes with coupling capacitors between them,
// the tone stack, and a power amp whose supply sags, into the load of a
// speaker. Its curves run at four times the rate.
type amplifier struct {
	*amplifierCircuit
	ready        bool
	knobs        [12]float32
	front        [4]section  // before the tubes, for those that aim them
	back         [14]section // after the power amp: the equalizer, the presence, the face, the master and the sliders
	treble       signal.OnePole
	gain, bright signal.Smooth
	over         signal.Quad
	stages       []tubeStage
	pots         [3]float32 // treble, middle, bass, from 0 to 1
	even         evenness
	tone         toneStack
	power        powerAmplifier
	transformer  signal.OnePole
	width, load  signal.StateVariable
	depth, level signal.Smooth
	buffer       [4 * MaxFrames]float32
}

func newAmplifier(circuit *amplifierCircuit) *amplifier {
	amplifier := &amplifier{amplifierCircuit: circuit, tone: toneStack{parts: circuit.stack}}
	for _, part := range circuit.tubes {
		amplifier.stages = append(amplifier.stages, tubeStage{amplifierTube: part, low: onePole(part.low), high: onePole(part.high), below: onePole(part.below),
			up: 1 / (part.up * part.up), down: 1 / (part.down * part.down), rootBefore: 1})
	}
	amplifier.power = powerAmplifier{rise: 1 / (circuit.sag * Rate), fall: 1 / (circuit.recover * Rate), swell: 1 / (cmp.Or(circuit.swell, 0.3) * Rate)}
	amplifier.transformer.Tune(circuit.low)
	amplifier.width.Tune(circuit.high, math.Sqrt2/2)
	amplifier.load.Tune(circuit.resonance, 1.2)
	for i, bell := range circuit.face {
		if bell.gain != 0 {
			amplifier.back[4+i].aim(signal.Bell, bell.frequency, bell.quality, bell.gain)
		}
	}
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
	a.back[0].aim(signal.LowShelf, 200, 0.7071, a.voice[0]+0.26*(bass-50))
	a.back[1].aim(signal.Bell, a.middle, 0.7, a.voice[1]+0.2*(middle-50))
	a.back[2].aim(signal.HighShelf, 2200, 0.7071, a.voice[2]+0.16*(treble-50))
}

// presence leaves the highs of the power amp less in its hands.
func (a *amplifier) presence(decibels float32) {
	a.back[3].aim(signal.HighShelf, 2600, 0.7071, decibels)
}

// loosen is what a soft supply does to the sound besides: the lows bloom and the edge goes.
func (a *amplifier) loosen(decibels float32) {
	a.back[8].aim(signal.LowShelf, 180, 0.7071, decibels)
	a.back[9].aim(signal.HighShelf, 1800, 0.7071, -decibels)
}

// master is how hard the power amp works. Turned down it is thin and fizzes; turned up
// it moves the speaker, whose lows swell, and rounds off the edge.
func (a *amplifier) master(value, least, most float32) float32 {
	a.back[8].aim(signal.LowShelf, 180, 0.7071, 0.14*(value-50))
	a.back[9].aim(signal.HighShelf, 1800, 0.7071, 0.12*(50-value))
	return taper(value, least, most)
}

func (a *amplifier) Process(samples, wanted []float32, _ *Context) {
	// the knobs glide, by the block, since what one adds here another takes away
	// there; the gains follow them by the frame
	knobs := a.knobs[:len(wanted)]
	for i, v := range wanted {
		if away := v - knobs[i]; a.ready && (away > 1e-3 || away < -1e-3) {
			knobs[i] += min(0.0005*float32(len(samples)), 1) * away
		} else {
			knobs[i] = v
		}
	}
	settings := a.set(a, knobs)
	a.even.follow(a, a.back[:])
	level := signal.Gain(settings.level + a.even.level + a.trim)
	if !a.ready {
		a.ready = true
		a.gain.Value, a.bright.Value, a.depth.Value, a.level.Value = settings.gain, settings.bright, settings.depth, level
		a.power.drive.Value, a.power.bias.Value, a.power.sag.Value = settings.drive, settings.bias, settings.sag
		a.power.gap.Value = settings.gap
		a.power.settle()
	}
	runSections(a.front[:], samples)
	a.treble.Tune(settings.corner)
	buffer := a.buffer[:4*len(samples)]
	for i, v := range samples {
		_, high := a.treble.Process(v)
		samples[i] = v*a.gain.Next(settings.gain) + high*a.bright.Next(settings.bright)
	}
	a.over.Up(buffer, samples)
	for i := range a.stages {
		if i == a.after && a.stack != nil {
			a.tone.run(buffer, a.pots)
		}
		a.stages[i].run(buffer)
	}
	a.power.run(buffer, &settings)
	a.over.Down(samples, buffer)
	a.transformer.HighPass(samples)
	for i, y := range samples {
		y, _, _ = a.width.Process(y)
		_, band, _ := a.load.Process(y)
		samples[i] = (y + a.depth.Next(settings.depth)*band) * a.level.Next(level)
	}
	runSections(a.back[:], samples)
}

// guitarBands is how much of a guitar through tubes an ear hears around each frequency.
var guitarBands = [...]struct{ frequency, power float32 }{{90, 0.7}, {180, 0.8}, {360, 1}, {720, 0.25}, {1400, 0.12}, {2800, 0.25}, {5600, 0.02}}

// evenness makes up for what filters add to a guitar, so that a knob for the tone is none
// for the volume.
type evenness struct {
	ready       bool
	bands       [len(guitarBands)]float32
	band, stale int     // the next, and how many are out of date
	level       float32 // in dB
}

// follow weighs one band in every block while the filters before the tubes of an amp or
// those behind them glide, and all of them at first.
func (e *evenness) follow(amplifier *amplifier, behind []section) {
	count := 1
	if !e.ready {
		count, e.stale = len(e.bands), len(e.bands)
		e.ready = true
	} else if gliding(amplifier.front[:]) || gliding(behind) {
		e.stale = len(e.bands)
	}
	if e.stale == 0 {
		return
	}
	for range count {
		e.bands[e.band] = amplifier.heard(behind, e.band)
		e.band = (e.band + 1) % len(e.bands)
		e.stale--
	}
	var sum float32
	for _, power := range e.bands {
		sum += power
	}
	e.level = -decibels(sum) / 2
}

// heard is how loud a band comes out behind the filters.
func (a *amplifier) heard(behind []section, band int) float32 {
	frequency := float64(guitarBands[band].frequency)
	first, last := answer(a.front[:], frequency), answer(behind, frequency)
	if a.stack != nil {
		first *= a.stack.answer(a.pots, frequency)
	}
	if a.clean {
		first *= first
	}
	speaker := math.Pow(frequency/float64(a.high), 4)
	return guitarBands[band].power * float32(first*last*last/(1+speaker))
}

// answer is how large sections make a steady wave.
func answer(sections []section, frequency float64) float64 {
	turn, whole := cmplx.Rect(1, 2*math.Pi*frequency/Rate), complex128(1)
	for i := range sections {
		if sections[i].ready {
			whole *= signal.Answer(turn, []signal.Section{sections[i].Section})
		}
	}
	return cmplx.Abs(whole)
}

func gliding(sections []section) bool {
	for i := range sections {
		if sections[i].moving {
			return true
		}
	}
	return false
}

// runSections runs a block through those that are aimed.
func runSections(all []section, samples []float32) {
	var ready [14]*section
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
	if sample*before >= 0 { // also when both are too small to tell apart
		return (sample + before) / (root + rootBefore), root
	}
	return (sample*sample/(root+1) - before*before/(rootBefore+1)) / (sample - before), root
}

// powerAmplifier is the pair of tubes that drives the speaker. Its supply falls as
// it works, and recovers. What it has to give is told from what comes in, not from
// what the weak supply makes of that, or it would pump by itself.
type powerAmplifier struct {
	rise, fall, swell  float32
	drive, bias, sag   signal.Smooth
	gap                signal.Smooth
	used, held         float32 // now, and for so long that the supply has caught up
	before, rootBefore float32
}

func (w *powerAmplifier) settle() {
	w.before = w.bias.Value
	_, w.rootBefore = tubeCurve(w.before, 0, 1, 1, 1)
}

func (w *powerAmplifier) run(buffer []float32, settings *amplifierSettings) {
	before, rootBefore := w.before, w.rootBefore
	var biased, rest float32
	for i := 0; i+4 <= len(buffer); i += 4 {
		drive, bias := w.drive.Next(settings.drive), w.bias.Next(settings.bias)
		if bias != biased {
			biased, rest = bias, bias/float32(math.Sqrt(float64(1+bias*bias)))
		}
		x := drive*0.25*(buffer[i]+buffer[i+1]+buffer[i+2]+buffer[i+3]) + bias
		y := x/float32(math.Sqrt(float64(1+x*x))) - rest
		if load := y * y / (y*y + 0.05); load > w.used {
			w.used += w.rise * (load - w.used)
		} else {
			w.used += w.fall * (load - w.used)
		}
		w.held += w.swell * (w.used - w.held)
		weak := 1 + w.sag.Next(settings.sag)*max(w.used-0.9*w.held, 0)
		supply := 1 / weak
		drive *= 0.75 + 0.25*weak // it bends the sooner, the less there is
		gap := w.gap.Next(settings.gap)
		for j := i; j < i+4; j++ {
			x := buffer[j]
			if gap > 0 {
				x -= 0.9 * x * gap / (x*x + gap)
			}
			x = drive*x + bias
			y, root := tubeCurve(x, before, rootBefore, 1, 1)
			before, rootBefore = x, root
			buffer[j] = supply * (y - rest)
		}
	}
	w.before, w.rootBefore = before, rootBefore
}

// sagging is how much a supply gives in at a knob from 0 to 100.
func sagging(value float32) float32 { return value * (0.0168 + 0.000022*value) }

// taper turns a knob from 0 to 100 into a gain between two levels in dB.
func taper(value, least, most float32) float32 { return signal.Gain(between(value, least, most)) }

// levelled is what a knob from 0 to 100 needs, in dB, for the amp to stay as loud:
// nothing in the middle, and a curve through both ends.
func levelled(value, least, most float32) float32 {
	x := value/50 - 1
	return 0.5 * x * (most - least + x*(most+least))
}

func between(value, least, most float32) float32 { return least + value/100*(most-least) }

// brightSwitch is the switch that lets the highs past the gain knob.
func brightSwitch(normal float32) Parameter {
	return switchKnob("bright", "Bright", normal, "off", "on")
}
