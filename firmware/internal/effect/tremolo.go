package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/dsp"

func init() {
	register(&Kind{Name: "tremolo", Title: "Tremolo", Group: "modulation",
		New: func() Block { return newTremolo() },
		Params: []Param{
			sweepRate(0.2, 20, 5),
			sweepSync,
			percentKnob("depth", "Depth", 0, 50),
			switchKnob("mode", "Mode", 0, "classic", "harmonic", "opto", "square"),
		}})
}

// tremolo turns the level up and down. Classic squashes a sine a little, as a
// valve's bias does; harmonic turns the lows and the highs in turns, split at
// 800 Hz; opto drives a lamp and a photo resistor; square chops, with its
// edges rounded off in about 3 ms.
type tremolo struct {
	lfo   lfo
	depth dsp.Smooth
	mode  crossfade
	split dsp.SVF
	lamp  lamp
	edge  [2]float32
}

func newTremolo() *tremolo {
	t := &tremolo{lfo: newLFO(5), depth: dsp.Smooth{Value: 0.5}, mode: newCrossfade(0)}
	// Q 0.5: the low pass less the high pass is an allpass, so the bands sum flat
	t.split.Tune(800, 0.5)
	return t
}

func (t *tremolo) Process(x, p []float32, c *Context) {
	hz := sweepTarget(p[0], p[1], c)
	t.mode.set(p[3])
	for i := range x {
		phase := t.lfo.next(hz)
		depth := t.depth.Next(p[2] / 100)
		s := dsp.Sine(phase)
		low, _, high := t.split.Process(x[i])
		high = -high
		square := float32(-1)
		if phase < 0.5 {
			square = 1
		}
		t.edge[0] += 0.014 * (square - t.edge[0])
		t.edge[1] += 0.014 * (t.edge[0] - t.edge[1])
		light := t.lamp.next(0.5+0.5*s, t.lfo.hz.Value)
		var out [2]float32
		for j, m := range [...]int{t.mode.from, t.mode.to} {
			if j == 0 && t.mode.t >= 1 {
				continue
			}
			switch m {
			case 0:
				out[j] = x[i] * swell(squash(s), depth)
			case 1:
				out[j] = low*swell(squash(s), depth) + high*swell(-squash(s), depth)
			case 2:
				out[j] = x[i] * swell(2*light-1, depth)
			default:
				out[j] = x[i] * swell(t.edge[1], depth)
			}
		}
		w := t.mode.next()
		x[i] = out[0] + w*(out[1]-out[0])
	}
}

// squash bends a sine towards a square, as tanh(1.5 s) / tanh(1.5).
func squash(s float32) float32 { return dsp.Tanh(1.5*s) * 1.10479 }

// swell is the level at m from -1 to 1: 1 at the top and 1 - depth at the
// bottom.
func swell(m, depth float32) float32 { return 1 - depth*(1-m)*0.5 }
