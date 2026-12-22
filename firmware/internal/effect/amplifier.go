package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/dsp"
)

// ampCircuit is what tells one built-in amp from another.
type ampCircuit struct {
	tubes []ampTube   // the last of them drives the power amp
	stack *stackParts // the tone controls, or nil
	after int         // how many tubes come before them
	// the power amp: how fast its supply sags and recovers, in seconds, the
	// band of its transformer, and the resonance of the speaker, which it
	// hardly holds
	sag, recover float32
	low, high    float32
	resonance    float32
	voice        [3]float32 // what it makes of the lows, the mids and the highs, in dB
	trim         float32    // in dB, to be as loud as the guitar
	set          func(a *amplifier, p []float32) ampSettings
}

// ampTube is a stage of an amp. It bends towards up where its grid conducts and
// towards down where it cuts off.
type ampTube struct {
	gain           float32
	low, high      float32 // Hz that its capacitors let through
	up, down       float32
	cathode, below float32 // how much its cathode takes back, and below which Hz
	charge         float32 // how fast the grid charges the capacitor before it, which chokes the tube
}

// ampSettings are the knobs, as the circuit feels them.
type ampSettings struct {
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
	*ampCircuit
	ready              bool
	knobs              [12]float32
	front, back        [4]section // before the tubes and after the power amp, for those that aim them
	treble             dsp.OnePole
	gain, bright       dsp.Smooth
	over               dsp.Oversampler4
	stages             []tubeStage
	pots               [3]float32 // treble, mid, bass, from 0 to 1
	tone               toneStack
	power              powerAmp
	transformer, width dsp.OnePole
	load               dsp.SVF
	depth, level       dsp.Smooth
	buf                [4 * MaxFrames]float32
}

func newAmplifier(c *ampCircuit) *amplifier {
	a := &amplifier{ampCircuit: c, tone: toneStack{parts: c.stack}}
	for _, t := range c.tubes {
		a.stages = append(a.stages, tubeStage{ampTube: t, low: onePole(t.low), high: onePole(t.high), below: onePole(t.below),
			up: 1 / (t.up * t.up), down: 1 / (t.down * t.down), s1: 1})
	}
	a.power = powerAmp{rise: 1 / (c.sag * Rate), fall: 1 / (c.recover * Rate)}
	a.transformer.Tune(c.low)
	a.width.Tune(c.high)
	a.load.Tune(c.resonance, 1.2)
	return a
}

// onePole is how far a filter of first order moves in a frame at four times the
// rate.
func onePole(hz float32) float32 {
	return float32(1 - math.Exp(-2*math.Pi*float64(hz)/(4*Rate)))
}

// eq turns the knobs of the tone stack, from 0 to 100. The power amp leans
// the same way, since a tone stack alone does little once the tubes after it
// clip. The pot of the bass turns in ratios.
func (a *amplifier) eq(bass, mid, treble float32) {
	a.pots = [3]float32{treble / 100, mid / 100, dsp.Exp2(5 * (bass/100 - 1))}
	a.back[0].aim(lowShelf, 200, 0.7071, a.voice[0]+0.18*(bass-50))
	a.back[1].aim(bell, 650, 0.6, a.voice[1]+0.14*(mid-50))
	a.back[2].aim(highShelf, 2200, 0.7071, a.voice[2]+0.12*(treble-50))
}

// presence leaves the highs of the power amp less in its hands.
func (a *amplifier) presence(db float32) { a.back[3].aim(highShelf, 3500, 0.7071, db) }

func (a *amplifier) Process(x, p []float32, _ *Context) {
	// the knobs glide, by the block, since what one adds here another takes away
	// there; the gains follow them by the frame
	knobs := a.knobs[:len(p)]
	for i, v := range p {
		if a.ready {
			knobs[i] += min(0.001*float32(len(x)), 1) * (v - knobs[i])
		} else {
			knobs[i] = v
		}
	}
	s := a.set(a, knobs)
	level := dsp.DB(s.level + a.trim)
	if !a.ready {
		a.ready = true
		a.gain.Value, a.bright.Value, a.depth.Value, a.level.Value = s.gain, s.bright, s.depth, level
		a.power.drive.Value, a.power.bias.Value, a.power.sag.Value = s.drive, s.bias, s.sag
		a.power.settle()
	}
	runSections(&a.front, x)
	a.treble.Tune(s.corner)
	buf := a.buf[:4*len(x)]
	for i, v := range x {
		_, high := a.treble.Process(v)
		v = v*a.gain.Next(s.gain) + high*a.bright.Next(s.bright)
		*(*[4]float32)(buf[4*i:]) = a.over.Up(v)
	}
	for i := range a.stages {
		if i == a.after && a.stack != nil {
			a.tone.run(buf, a.pots)
		}
		a.stages[i].run(buf)
	}
	a.power.run(buf, &s)
	for i := range x {
		y := a.over.Down(*(*[4]float32)(buf[4*i:]))
		_, y = a.transformer.Process(y)
		y, _ = a.width.Process(y)
		_, band, _ := a.load.Process(y)
		x[i] = (y + a.depth.Next(s.depth)*band) * a.level.Next(level)
	}
	runSections(&a.back, x)
}

func runSections(sections *[4]section, x []float32) {
	for i := range sections {
		s := &sections[i]
		if !s.ready {
			continue
		}
		if s.moving {
			for j, v := range x {
				x[j] = s.process(v)
			}
			continue
		}
		a1, a2, a3, m0, m1, m2, s1, s2 := s.a1, s.a2, s.a3, s.m0, s.m1, s.m2, s.s1, s.s2
		for j, v := range x {
			band := a1*s1 + a2*(v-s2)
			low := s2 + a2*s1 + a3*(v-s2)
			s1, s2 = 2*band-s1, 2*low-s2
			x[j] = m0*v + m1*band + m2*low
		}
		s.s1, s.s2 = s1, s2
	}
}

// tubeStage is a tube at work. Its curve is x/√(1+x²/k²), whose mean between two
// frames, which folds back fewer harmonics (see dsp.SoftClip), needs only their
// two square roots.
type tubeStage struct {
	ampTube
	low, high, below float32 // as parts of the way in a frame
	up, down         float32 // 1/k²
	grid, cathode    float32
	plate            float32
	x1, s1           float32
	// the last four frames: the slow parts hear the tube that late, so that the
	// processor can work on several frames at once
	past [4]float32
}

func (s *tubeStage) run(buf []float32) {
	grid, cathode, plate, x1, s1 := s.grid, s.cathode, s.plate, s.x1, s.s1
	gain, back, charge, knee := s.gain, s.ampTube.cathode, s.charge*s.low, 0.4*s.ampTube.up
	low, high, below, up, down := s.low, s.high, s.below, s.up, s.down
	y1, y2, y3, y4 := s.past[0], s.past[1], s.past[2], s.past[3]
	for i, v := range buf {
		v *= gain
		x := v - grid - back*cathode
		y, root := tubeCurve(x, x1, s1, up, down)
		x1, s1 = x, root
		grid = (1-low)*grid + low*v + charge*max(y4-knee, 0)
		cathode = (1-below)*cathode + below*y4
		plate = (1-high)*plate + high*y
		buf[i] = -plate
		y1, y2, y3, y4 = y, y1, y2, y3
	}
	s.grid, s.cathode, s.plate, s.x1, s.s1 = grid, cathode, plate, x1, s1
	s.past = [4]float32{y1, y2, y3, y4}
}

// tubeCurve returns the mean of the curve from x1 to x, and the root of x for
// the next frame.
func tubeCurve(x, x1, s1, up, down float32) (y, s float32) {
	k := down
	if x > 0 {
		k = up
	}
	s = float32(math.Sqrt(float64(1 + k*x*x)))
	if (x > 0) == (x1 > 0) {
		return (x + x1) / (s + s1), s
	}
	return (x*x/(s+1) - x1*x1/(s1+1)) / (x - x1), s
}

// powerAmp is the pair of tubes that drives the speaker. Its supply falls as
// it works, and recovers.
type powerAmp struct {
	rise, fall       float32
	drive, bias, sag dsp.Smooth
	used             float32
	x1, s1           float32
}

func (w *powerAmp) settle() {
	w.x1 = w.bias.Value
	_, w.s1 = tubeCurve(w.x1, 0, 1, 1, 1)
}

func (w *powerAmp) run(buf []float32, s *ampSettings) {
	x1, s1 := w.x1, w.s1
	for i := 0; i+4 <= len(buf); i += 4 {
		drive, bias := w.drive.Next(s.drive), w.bias.Next(s.bias)
		supply := 1 / (1 + w.sag.Next(s.sag)*w.used)
		rest := bias / float32(math.Sqrt(float64(1+bias*bias)))
		var sum float32
		for j := i; j < i+4; j++ {
			x := drive*buf[j] + bias
			y, root := tubeCurve(x, x1, s1, 1, 1)
			x1, s1 = x, root
			y -= rest
			sum += 0.25 * y * y
			buf[j] = supply * y
		}
		if sum > w.used {
			w.used += w.rise * (sum - w.used)
		} else {
			w.used += w.fall * (sum - w.used)
		}
	}
	w.x1, w.s1 = x1, s1
}

// taper turns a knob from 0 to 100 into a gain between two levels in dB.
func taper(v, least, most float32) float32 { return dsp.DB(between(v, least, most)) }

func between(v, least, most float32) float32 { return least + v/100*(most-least) }

// brightSwitch is the switch that lets the highs past the gain knob.
func brightSwitch(normal float32) Param { return switchKnob("bright", "Bright", normal, "off", "on") }
