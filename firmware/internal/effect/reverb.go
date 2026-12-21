package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/dsp"
)

func init() {
	register(&Kind{Name: "reverb", Title: "Reverb", Group: "reverb", New: newReverb, Params: []Param{
		{Name: "mode", Title: "Mode", Max: 2, Default: 1, Choices: []string{"room", "hall", "plate"}},
		// longer than 10 s would still ring after the 30 s that a tail may take
		{Name: "decay", Title: "Decay", Unit: "s", Min: 0.2, Max: 10, Default: 2, Log: true},
		{Name: "pre", Title: "Pre-delay", Unit: "ms", Max: 200, Default: 10},
		{Name: "mix", Title: "Mix", Unit: "%", Max: 100, Default: 25},
		{Name: "low", Title: "Low cut", Unit: "Hz", Min: 20, Max: 1000, Default: 120, Log: true},
		{Name: "high", Title: "High cut", Unit: "Hz", Min: 1000, Max: 16000, Default: 6000, Log: true},
		{Name: "modulation", Title: "Modulation", Unit: "%", Max: 100, Default: 30},
	}})
}

// A reverb is a diffuser, which smears each sound into many echoes, in front
// of a feedback delay network of eight lines mixed by a Householder matrix,
// after Signalsmith Audio's "Let's Write A Reverb" (MIT):
// https://signalsmith-audio.co.uk/writing/2021/lets-write-a-reverb/
//
// The modes are three spaces. A room is small: its walls are heard first, as
// separate reflections, and it is smeared less, so it keeps some grain. A hall
// is large: it builds up slowly, its walls take the highs, and its lows ring
// on longest. A plate is a sheet of steel: dense at once, with no walls to be
// heard, bright, and thin in the lows.

type space struct {
	diffuse        float32 // ms of the longest step of the diffuser
	stages         int     // steps of the diffuser: fewer leave more grain
	shortest, most float32 // ms of the lines of the network
	modulation     float32 // ms of the most that the lines move
	bright         float32 // times the high cut that the lines damp at
	lows           float32 // times the decay that the lows below 300 Hz take
	thin           float32 // Hz below which the space takes nothing in
	walls          float32 // level of the reflections from the walls
	output         float32
	reflections    [8]float32 // ms after the sound
	steps          [4][8]int
	flips          [4][8]float32
	lengths        [8]float32
}

var spaces = [3]space{
	{diffuse: 12, stages: 3, shortest: 20, most: 55, modulation: 0.3, bright: 0.8, lows: 1, walls: 0.9, output: 0.2,
		reflections: [8]float32{3.1, 5.3, 7.9, 10.4, 13.7, 17.2, 22.9, 29.5}},
	{diffuse: 70, stages: 4, shortest: 110, most: 260, modulation: 1.3, bright: 0.5, lows: 1.5, output: 0.3},
	{diffuse: 5, stages: 4, shortest: 17, most: 43, modulation: 0.15, bright: 2.5, lows: 0.8, thin: 220, output: 0.2},
}

func init() {
	seed := uint32(7)
	random := func() float32 {
		seed = seed*1664525 + 1013904223
		return float32(seed>>8) / (1 << 24)
	}
	for m := range spaces {
		s := &spaces[m]
		step := s.diffuse
		for i := range s.steps {
			for c := range 8 {
				// each channel takes a delay from its own part of the step,
				// so that no two are close
				ms := step * (float32(c) + random()) / 8
				s.steps[i][c] = max(1, int(ms*Rate/1000))
				s.flips[i][c] = 1
				if random() < 0.5 {
					s.flips[i][c] = -1
				}
			}
			step /= 2
		}
		for c := range 8 {
			// spread over the range by ratios, with a little randomness so
			// that no lengths share a factor by design
			r := (float32(c) + 0.6*random()) / 8
			ms := s.shortest * float32(math.Pow(float64(s.most/s.shortest), float64(r)))
			s.lengths[c] = float32(math.Round(float64(ms * Rate / 1000)))
		}
	}
}

type reverb struct {
	mode    int     // the one that the lines are set for
	gain    float32 // fades the wet sound out and in while the mode changes
	started bool

	pre      *dsp.Delay
	preDelay float32 // frames, gliding
	diffuser [4][8]*dsp.Line
	lines    [8]*dsp.Delay
	damp     [8]dsp.OnePole
	split    [8]dsp.OnePole // the lows of each line, which may decay apart
	lfo      [8]dsp.LFO
	feedback [8]float32
	bass     [8]float32 // what the lows get on top of the feedback
	low      dsp.OnePole
	tone     dsp.OnePole // what the space takes in is as dark as what it keeps
	wall     dsp.OnePole

	decay, lowHz, highHz float32 // log2, smoothed
	depth                dsp.Smooth
	wet, dry             dsp.Smooth
	rest                 rest
}

func newReverb() Block {
	r := &reverb{pre: dsp.NewDelay(Rate/5 + Rate/25)}
	for i := range r.diffuser {
		for c := range r.diffuser[i] {
			most := 0
			for _, s := range spaces {
				most = max(most, s.steps[i][c])
			}
			r.diffuser[i][c] = dsp.NewLine(most)
		}
	}
	for c := range r.lines {
		most := float32(0)
		for _, s := range spaces {
			most = max(most, s.lengths[c]+s.modulation*Rate/1000)
		}
		r.lines[c] = dsp.NewDelay(int(most) + 4)
		r.lfo[c].Phase = float32(c) / 8
	}
	r.rest.clear = r.clear
	r.set(1)
	return r
}

// set gives the lines the lengths of a mode, forgetting what they hold.
func (r *reverb) set(mode int) {
	r.mode = mode
	s := &spaces[mode]
	for i := range r.diffuser {
		for c, l := range r.diffuser[i] {
			l.SetLength(s.steps[i][c])
		}
	}
	r.clear()
}

func (r *reverb) clear() {
	r.pre.Clear()
	r.tone.Reset()
	for i := range r.diffuser {
		for _, l := range r.diffuser[i] {
			l.Clear()
		}
	}
	for c := range r.lines {
		r.lines[c].Clear()
		r.damp[c].Reset()
		r.split[c].Reset()
	}
}

func (r *reverb) Process(x, p []float32, _ *Context) {
	if r.rest.asleep(x) {
		return
	}
	mode := min(max(int(p[0]+0.5), 0), 2)
	wet, dry := balance(p[3])
	if !r.started {
		r.started = true
		if mode != r.mode {
			r.set(mode)
		}
		r.decay, r.lowHz, r.highHz = octaves(p[1]), octaves(p[4]), octaves(p[5])
		r.preDelay = p[2] * Rate / 1000
		r.gain, r.dry.Value = 1, dry
	}
	s := &spaces[r.mode]
	r.decay += 0.05 * (octaves(p[1]) - r.decay)
	r.lowHz += 0.1 * (octaves(p[4]) - r.lowHz)
	r.highHz += 0.1 * (octaves(p[5]) - r.highHz)
	r.low.Tune(max(hertz(r.lowHz), s.thin))
	r.wall.Tune(hertz(r.highHz))
	r.tone.Tune(min(hertz(r.highHz)*s.bright, 20000))
	seconds := hertz(r.decay)
	for c := range r.lines {
		// each pass through a line loses its share of 60 dB in the time
		pass := func(seconds float32) float32 {
			return float32(math.Pow(10, -3*float64(s.lengths[c])/(float64(seconds)*Rate)))
		}
		r.feedback[c] = pass(seconds)
		r.bass[c] = pass(seconds*s.lows) - r.feedback[c]
		r.damp[c].Tune(min(hertz(r.highHz)*s.bright, 20000))
		r.split[c].Tune(300)
	}
	depth := p[6] / 100 * s.modulation * Rate / 1000
	preDelay := p[2] * Rate / 1000
	// the wet sound fades out, the lines change, and it fades in again
	target := float32(1)
	if mode != r.mode {
		target = 0
	}

	var loud float32
	for i, in := range x {
		r.preDelay += min(max(0.0005*(preDelay-r.preDelay), -0.5), 0.5)
		r.pre.Write(in)
		_, v := r.low.Process(r.pre.Read(max(r.preDelay, 1)))
		v, _ = r.tone.Process(v)
		var walls float32
		if s.walls > 0 {
			for j, ms := range s.reflections {
				// each farther wall is fainter, and they alternate in sign
				w := s.walls / float32(j+1) * float32(1-2*(j&1))
				walls += w * r.pre.Read(max(r.preDelay, 1)+ms*Rate/1000)
			}
			walls, _ = r.wall.Process(walls)
			_, walls = r.low.Process(walls)
		}

		var ch [8]float32
		for c := range ch {
			ch[c] = v
		}
		for step := range s.stages {
			for c, l := range r.diffuser[step] {
				ch[c] = s.flips[step][c] * l.Process(ch[c])
			}
			dsp.Hadamard(&ch)
		}

		var y [8]float32
		d := r.depth.Next(depth)
		for c, l := range r.lines {
			y[c] = l.Read(s.lengths[c] - 1 + d*(1+dsp.Sine(r.lfo[c].Next(0.13+0.07*float32(c)))))
		}
		dsp.Householder(&y)
		var out float32
		for c, l := range r.lines {
			lows, _ := r.split[c].Process(y[c])
			v, _ := r.damp[c].Process(r.feedback[c]*y[c] + r.bass[c]*lows)
			v += ch[c]
			l.Write(v)
			if c&1 == 0 {
				out += v
			} else {
				out -= v
			}
		}
		out = (out*s.output + walls) * r.gain
		loud = max(loud, out, -out)
		x[i] = r.dry.Next(dry)*in + r.wet.Next(wet)*out

		r.gain = towards(r.gain, target, 1.0/fade)
		if r.gain == 0 && mode != r.mode {
			r.set(mode)
			s, target = &spaces[mode], 1
		}
	}
	r.rest.update(loud, len(x), Rate)
}
