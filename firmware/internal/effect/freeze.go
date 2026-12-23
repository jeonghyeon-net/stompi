package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	milliseconds := func(name, title string, least, most, normal float32) Parameter {
		return Parameter{Name: name, Title: title, Unit: "ms", Min: least, Max: most, Default: normal, Log: true}
	}
	register(&Kind{Name: "freeze", Title: "Freeze", Group: "pitch",
		About: "Holds a chord while you play over it",
		New:   newFreeze, Parameters: []Parameter{
			switchKnob("hold", "Hold", 0, "each pick", "for ever", "let go"),
			milliseconds("attack", "Attack", 50, 8000, 150).with("hold", 0, 1),
			milliseconds("release", "Release", 100, 12000, 800).with("hold", 0),
			Parameter{Name: "decay", Title: "Decay", Unit: "s", Min: 0.5, Max: 15, Default: 12, Log: true}.with("hold", 0),
			percentKnob("motion", "Motion", 0, 25).with("hold", 0, 1),
			Parameter{Name: "tone", Title: "Tone", Unit: "Hz", Min: 100, Max: 5000, Default: 2500, Log: true}.with("hold", 0, 1),
			percentKnob("pad", "Pad", 0, 70).with("hold", 0, 1),
			percentKnob("dry", "Dry", 0, 50),
		}})
}

const (
	freezeRate = Rate / 4
	freezeSize = 2048 // frames at that rate that it hears a chord by, 170 ms
	partials   = 40
	freezeTick = 32 // frames at that rate between changes of level
	freezeEach = 8  // partials that a step of take works out
	freezeStep = Frames / 4
	freezeLate = (3 + partials/freezeEach) * freezeStep
)

// freeze holds the chord just played for as long as one likes, as a pad. A
// fifth of a second after a pick it takes the spectrum of the chord, finds its
// partials and plays them on, each a sine at its own frequency and level that
// starts in phase with the strings. Motion lets each swell and fade slowly by
// itself. A new chord fades in while the last one fades out.
type freeze struct {
	down, up signal.Quad
	four     [4]float32
	out      [4]float32
	frame    int
	past     [2 * freezeSize]float32
	at, tick int
	level    signal.Envelope
	picks    picks
	onsets   int
	hold     int
	due      int // frames until it takes a chord, or 0

	transform       *signal.Transform
	window          [freezeSize]float32
	block, spectrum [freezeSize]float32
	size            [freezeSize / 2]float32
	most            float32
	peaks           [freezeSize / 4]int
	found           int
	taking          int // the frames since take began, or 0

	layers   [5]layer
	taken    layer // waits until one of the layers is free
	waiting  bool
	pad, dry signal.Smooth
	drift    drift
}

type layer struct {
	waves      [partials]held
	count      int
	gain, goal float32
	fall       float32 // as it decays
	quick      bool    // it must make room
}

type held struct {
	real, imaginary, turnReal, turnImaginary float32 // the sine, and its turn a frame
	frequency, size                          float32
	gain, step                               float32 // what it plays at now, and the change a frame
	sway, rate                               float32 // phase and turns a tick of its motion
}

func newFreeze() Block {
	freeze := &freeze{transform: signal.NewTransform(freezeSize), drift: drift{seed: 5}}
	for i := range freeze.window {
		freeze.window[i] = float32(0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/freezeSize))
	}
	freeze.level.Times(0.001, 0.1)
	return freeze
}

func (f *freeze) Process(samples, knobs []float32, _ *Context) {
	hold := int(knobs[0] + 0.5)
	for i, in := range samples {
		f.four[f.frame] = in
		pad := f.out[f.frame]
		if f.frame++; f.frame == 4 {
			f.frame = 0
			var slow [1]float32
			f.down.Down(slow[:], f.four[:])
			slow[0] = f.next(slow[0], hold, knobs)
			f.up.Up(f.out[:], slow[:])
		}
		f.picks.next(in)
		f.level.Next(in)
		samples[i] = f.dry.Next(knobs[7]/100)*in + f.pad.Next(knobs[6]/50)*pad
	}
}

// playing returns the layer that fades in or is held, or nil.
func (f *freeze) playing() *layer {
	for i := range f.layers {
		if f.layers[i].goal > 0 {
			return &f.layers[i]
		}
	}
	return nil
}

func (f *freeze) next(sample float32, hold int, knobs []float32) (sum float32) {
	f.at = (f.at + 1) % freezeSize
	f.past[f.at], f.past[f.at+freezeSize] = sample, sample
	if f.onsets != f.picks.onsets {
		f.onsets = f.picks.onsets
		if hold == 0 || hold == 1 && f.playing() == nil {
			f.due = freezeRate / 5
			if playing := f.playing(); playing != nil && f.level.Level > 0.002 {
				playing.goal = 0 // it goes while the next one is heard
			}
		}
	}
	if hold == 1 && f.hold != 1 && f.due == 0 && f.level.Level > 0.002 && f.playing() == nil {
		f.due = 1 // what sounds just now
	}
	f.hold = hold
	if f.due > 0 {
		if f.due--; f.due == 0 && f.level.Level > 0.002 && hold != 2 {
			f.taking = 1
		}
	}
	if f.taking > 0 {
		if f.taking%freezeStep == 1 {
			f.take(f.taking / freezeStep)
		}
		if f.taking++; f.taking > freezeLate+1 {
			f.taking, f.waiting = 0, f.taken.count > 0
		}
	}
	for l := range f.layers {
		layer := &f.layers[l]
		for i := range layer.waves[:layer.count] {
			held := &layer.waves[i]
			held.real, held.imaginary = held.real*held.turnReal-held.imaginary*held.turnImaginary, held.real*held.turnImaginary+held.imaginary*held.turnReal
			held.gain += held.step
			sum += held.real * held.gain
		}
	}
	if f.tick++; f.tick == freezeTick {
		f.tick = 0
		f.fade(hold, knobs)
	}
	return sum
}

// fade moves the levels on, a tick at a time.
func (f *freeze) fade(hold int, knobs []float32) {
	const second = freezeRate / freezeTick
	attack, release := 1000/(knobs[1]*second), 1000/(knobs[2]*second)
	decay, motion := float32(1), knobs[4]/100
	if hold == 0 {
		decay = signal.Exp2(-10 / (knobs[3] * second)) // 60 dB
	}
	if f.waiting {
		// the last one goes; if none is free, the quietest makes room at once
		quietest := &f.layers[0]
		for i := range f.layers {
			layer := &f.layers[i]
			layer.goal = 0
			if layer.gain*layer.fall < quietest.gain*quietest.fall {
				quietest = layer
			}
		}
		if quietest.gain == 0 {
			*quietest, f.waiting = f.taken, false
			quietest.goal = 1
		} else {
			quietest.quick = true
		}
	}
	for i := range f.layers {
		layer := &f.layers[i]
		if hold == 2 {
			layer.goal = 0
		}
		if layer.gain == 0 && layer.goal == 0 {
			layer.count = 0 // silent since the last tick
			continue
		}
		switch {
		case layer.quick:
			layer.gain = towards(layer.gain, 0, 0.1)
		case layer.goal > layer.gain:
			layer.gain = towards(layer.gain, layer.goal, attack)
		default:
			layer.gain = towards(layer.gain, layer.goal, release)
		}
		if layer.fall *= decay; layer.fall < 1e-6 {
			layer.gain, layer.goal = 0, 0
		}
		gain := curve(layer.gain) * layer.fall
		for j := range layer.waves[:layer.count] {
			held := &layer.waves[j]
			held.sway += (0.5 + 1.5*motion) * held.rate
			tone := held.frequency / knobs[5]
			g := gain * held.size / (1 + tone*tone*tone*tone)
			g *= signal.Exp2(motion * (3*signal.Sine(held.sway) - 1))
			held.step = (g - held.gain) * (1.0 / freezeTick)
			// keep the sine at its size
			s := 1.5 - 0.5*(held.real*held.real+held.imaginary*held.imaginary)
			held.real *= s
			held.imaginary *= s
		}
	}
}

// take finds the partials of the last sound, in steps, one a block, so that no
// block has to wait for all of it.
func (f *freeze) take(step int) {
	layer := &f.taken
	switch step {
	case 0:
		for i, v := range f.past[f.at+1 : f.at+1+freezeSize] {
			f.block[i] = v * f.window[i]
		}
	case 1:
		f.transform.Forward(f.spectrum[:], f.block[:])
	case 2:
		f.most = 0
		for k := 1; k < len(f.size); k++ {
			real, imaginary := f.bin(k)
			f.size[k] = float32(math.Sqrt(float64(real*real + imaginary*imaginary)))
			f.most = max(f.most, f.size[k])
		}
		f.found = 0
		for k := 5; k < freezeSize*5/12; k++ {
			if s := f.size[k]; s > 0.001*f.most && s > f.size[k-1] && s >= f.size[k+1] {
				f.peaks[f.found] = k
				f.found++
			}
		}
		layer.count, layer.fall, layer.gain, layer.quick = min(f.found, partials), 1, 0, false
	default:
		// the loudest first, as many as there is room for
		from := (step - 3) * freezeEach
		peaks := f.peaks[:f.found]
		for i := from; i < min(from+freezeEach, layer.count); i++ {
			best := i
			for j := i + 1; j < len(peaks); j++ {
				if f.size[peaks[j]] > f.size[peaks[best]] {
					best = j
				}
			}
			peaks[i], peaks[best] = peaks[best], peaks[i]
			layer.waves[i] = f.partial(peaks[i])
		}
	}
}

func (f *freeze) bin(index int) (real, imaginary float32) {
	i := index&^3<<1 | index&3 // as the transform keeps its bins
	return f.spectrum[i], f.spectrum[i+4]
}

// partial works out a sine from the peak at a bin: how a Hann window spreads
// it over two bins tells where between them it is.
func (f *freeze) partial(index int) held {
	side, r := 1, f.size[index+1]/f.size[index]
	if f.size[index-1] > f.size[index+1] {
		side, r = -1, f.size[index-1]/f.size[index]
	}
	off := float64((2*r - 1) / (r + 1))
	off = min(max(off, 0), 0.5)
	spread := 1.0
	if off > 1e-3 {
		spread = math.Sin(math.Pi*off) / (math.Pi * off) / (1 - off*off)
	}
	off *= float64(side)
	turn := 2 * math.Pi * (float64(index) + off) / freezeSize
	real, imaginary := f.bin(index)
	phase := math.Atan2(float64(imaginary), float64(real)) - math.Pi*off + turn*(freezeSize-1+freezeLate)
	s, c := math.Sincos(phase)
	bend, offset := math.Sincos(turn)
	return held{real: float32(c), imaginary: float32(s), turnReal: float32(offset), turnImaginary: float32(bend),
		frequency: float32(turn * freezeRate / (2 * math.Pi)), size: float32(float64(f.size[index]) * 4 / freezeSize / spread),
		sway: f.drift.random(), rate: (0.1 + 0.6*f.drift.random()) * freezeTick / freezeRate}
}
