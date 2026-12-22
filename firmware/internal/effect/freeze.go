package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	ms := func(name, title string, least, most, normal float32) Param {
		return Param{Name: name, Title: title, Unit: "ms", Min: least, Max: most, Default: normal, Log: true}
	}
	register(&Kind{Name: "freeze", Title: "Freeze", Group: "pitch",
		About: "Holds a chord while you play over it",
		New:   newFreeze, Params: []Param{
			switchKnob("hold", "Hold", 0, "each pick", "for ever", "let go"),
			ms("attack", "Attack", 50, 8000, 250),
			ms("release", "Release", 20, 5000, 800),
			{Name: "decay", Title: "Decay", Unit: "s", Min: 0.5, Max: 15, Default: 12, Log: true},
			percentKnob("motion", "Motion", 0, 40),
			{Name: "tone", Title: "Tone", Unit: "Hz", Min: 100, Max: 5000, Default: 2500, Log: true},
			percentKnob("pad", "Pad", 0, 75),
			percentKnob("dry", "Dry", 0, 80),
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

	fft             *signal.Transform
	window          [freezeSize]float32
	block, spectrum [freezeSize]float32
	size            [freezeSize / 2]float32
	most            float32
	peaks           [freezeSize / 4]int
	found           int
	taking          int // the frames since take began, or 0

	layers   [3]layer
	taken    layer // waits until one of the layers is free
	waiting  bool
	pad, dry signal.Smooth
	drift    drift
}

type layer struct {
	waves      [partials]held
	n          int
	gain, goal float32
	fall       float32 // as it decays
	quick      bool    // it must make room
}

type held struct {
	r, i, dr, di float32 // the sine, and its turn a frame
	hz, size     float32
	gain, step   float32 // what it plays at now, and the change a frame
	sway, rate   float32 // phase and turns a tick of its motion
}

func newFreeze() Block {
	f := &freeze{fft: signal.NewTransform(freezeSize), drift: drift{seed: 5}}
	for i := range f.window {
		f.window[i] = float32(0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/freezeSize))
	}
	f.level.Times(0.001, 0.1)
	return f
}

func (f *freeze) Process(x, p []float32, _ *Context) {
	hold := int(p[0] + 0.5)
	for i, in := range x {
		f.four[f.frame] = in
		y := f.out[f.frame]
		if f.frame++; f.frame == 4 {
			f.frame = 0
			var slow [1]float32
			f.down.Down(slow[:], f.four[:])
			slow[0] = f.next(slow[0], hold, p)
			f.up.Up(f.out[:], slow[:])
		}
		f.picks.next(in)
		f.level.Next(in)
		x[i] = f.dry.Next(p[7]/100)*in + f.pad.Next(p[6]/50)*y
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

func (f *freeze) next(x float32, hold int, p []float32) (y float32) {
	f.at = (f.at + 1) % freezeSize
	f.past[f.at], f.past[f.at+freezeSize] = x, x
	if f.onsets != f.picks.onsets {
		f.onsets = f.picks.onsets
		if hold == 0 || hold == 1 && f.playing() == nil {
			f.due = freezeRate / 5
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
			f.taking, f.waiting = 0, f.taken.n > 0
		}
	}
	for l := range f.layers {
		l := &f.layers[l]
		for i := range l.waves[:l.n] {
			w := &l.waves[i]
			w.r, w.i = w.r*w.dr-w.i*w.di, w.r*w.di+w.i*w.dr
			w.gain += w.step
			y += w.r * w.gain
		}
	}
	if f.tick++; f.tick == freezeTick {
		f.tick = 0
		f.fade(hold, p)
	}
	return y
}

// fade moves the levels on, a tick at a time.
func (f *freeze) fade(hold int, p []float32) {
	const second = freezeRate / freezeTick
	attack, release := 1000/(p[1]*second), 1000/(p[2]*second)
	decay, motion := float32(1), p[4]/100
	if hold == 0 {
		decay = signal.Exp2(-10 / (p[3] * second)) // 60 dB
	}
	if f.waiting {
		// the last one goes; if none is free, the quietest makes room at once
		quietest := &f.layers[0]
		for i := range f.layers {
			l := &f.layers[i]
			l.goal = 0
			if l.gain*l.fall < quietest.gain*quietest.fall {
				quietest = l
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
		l := &f.layers[i]
		if hold == 2 {
			l.goal = 0
		}
		if l.gain == 0 && l.goal == 0 {
			l.n = 0 // silent since the last tick
			continue
		}
		switch {
		case l.quick:
			l.gain = towards(l.gain, 0, 0.1)
		case l.goal > l.gain:
			l.gain = towards(l.gain, l.goal, attack)
		default:
			l.gain = towards(l.gain, l.goal, release)
		}
		if l.fall *= decay; l.fall < 1e-6 {
			l.gain, l.goal = 0, 0
		}
		gain := curve(l.gain) * l.fall
		for j := range l.waves[:l.n] {
			w := &l.waves[j]
			w.sway += (0.5 + 1.5*motion) * w.rate
			tone := w.hz / p[5]
			g := gain * w.size / (1 + tone*tone*tone*tone)
			g *= signal.Exp2(motion * (3*signal.Sine(w.sway) - 1))
			w.step = (g - w.gain) * (1.0 / freezeTick)
			// keep the sine at its size
			s := 1.5 - 0.5*(w.r*w.r+w.i*w.i)
			w.r *= s
			w.i *= s
		}
	}
}

// take finds the partials of the last sound, in steps, one a block, so that no
// block has to wait for all of it.
func (f *freeze) take(step int) {
	t := &f.taken
	switch step {
	case 0:
		for i, v := range f.past[f.at+1 : f.at+1+freezeSize] {
			f.block[i] = v * f.window[i]
		}
	case 1:
		f.fft.Forward(f.spectrum[:], f.block[:])
	case 2:
		f.most = 0
		for k := 1; k < len(f.size); k++ {
			re, im := f.bin(k)
			f.size[k] = float32(math.Sqrt(float64(re*re + im*im)))
			f.most = max(f.most, f.size[k])
		}
		f.found = 0
		for k := 5; k < freezeSize*5/12; k++ {
			if s := f.size[k]; s > 0.001*f.most && s > f.size[k-1] && s >= f.size[k+1] {
				f.peaks[f.found] = k
				f.found++
			}
		}
		t.n, t.fall, t.gain, t.quick = min(f.found, partials), 1, 0, false
	default:
		// the loudest first, as many as there is room for
		from := (step - 3) * freezeEach
		peaks := f.peaks[:f.found]
		for i := from; i < min(from+freezeEach, t.n); i++ {
			best := i
			for j := i + 1; j < len(peaks); j++ {
				if f.size[peaks[j]] > f.size[peaks[best]] {
					best = j
				}
			}
			peaks[i], peaks[best] = peaks[best], peaks[i]
			t.waves[i] = f.partial(peaks[i])
		}
	}
}

func (f *freeze) bin(k int) (re, im float32) {
	i := k&^3<<1 | k&3 // as the transform keeps its bins
	return f.spectrum[i], f.spectrum[i+4]
}

// partial works out a sine from the peak at a bin: how a Hann window spreads
// it over two bins tells where between them it is.
func (f *freeze) partial(k int) held {
	side, r := 1, f.size[k+1]/f.size[k]
	if f.size[k-1] > f.size[k+1] {
		side, r = -1, f.size[k-1]/f.size[k]
	}
	off := float64((2*r - 1) / (r + 1))
	off = min(max(off, 0), 0.5)
	spread := 1.0
	if off > 1e-3 {
		spread = math.Sin(math.Pi*off) / (math.Pi * off) / (1 - off*off)
	}
	off *= float64(side)
	turn := 2 * math.Pi * (float64(k) + off) / freezeSize
	re, im := f.bin(k)
	phase := math.Atan2(float64(im), float64(re)) - math.Pi*off + turn*(freezeSize-1+freezeLate)
	s, c := math.Sincos(phase)
	ds, dc := math.Sincos(turn)
	return held{r: float32(c), i: float32(s), dr: float32(dc), di: float32(ds),
		hz: float32(turn * freezeRate / (2 * math.Pi)), size: float32(float64(f.size[k]) * 4 / freezeSize / spread),
		sway: f.drift.random(), rate: (0.1 + 0.6*f.drift.random()) * freezeTick / freezeRate}
}
