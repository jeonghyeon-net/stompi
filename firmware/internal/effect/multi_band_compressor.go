package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	threshold := func(name, title string, normal float32) Param {
		return Param{Name: name, Title: title, Unit: "dB", Min: -70, Max: 0, Default: normal}
	}
	gain := func(name, title string, normal float32) Param {
		return Param{Name: name, Title: title, Unit: "dB", Min: -18, Max: 24, Default: normal}
	}
	register(&Kind{Name: "multi-band-compressor", Title: "Multi-Band Compressor", Group: "dynamics",
		About: "Compresses lows, middles and highs each on their own",
		New:   func() Block { return &multiband{} },
		Params: []Param{
			{Name: "low", Title: "Low crossover", Unit: "Hz", Min: 60, Max: 600, Default: 220, Log: true},
			{Name: "high", Title: "High crossover", Unit: "Hz", Min: 600, Max: 10000, Default: 1800, Log: true},
			threshold("threshold1", "Low threshold", -42), gain("gain1", "Low gain", 14),
			threshold("threshold2", "Middle threshold", -42), gain("gain2", "Middle gain", 4),
			threshold("threshold3", "High threshold", -58), gain("gain3", "High gain", 18),
			{Name: "ratio", Title: "Ratio", Min: 1, Max: 20, Default: 5, Log: true},
			{Name: "attack", Title: "Attack", Unit: "ms", Min: 0.5, Max: 200, Default: 8, Log: true},
			{Name: "release", Title: "Release", Unit: "ms", Min: 20, Max: 2000, Default: 120, Log: true},
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// multiband compresses the lows, the mids and the highs each on its own, so
// that a low string does not duck the shine of the high ones.
type multiband struct {
	sides          [2]threeBand
	low, high      glide
	cuts           [3]detector
	thresholds     [3]ease
	gains          [3]ease
	slope, blended ease
}

func (m *multiband) Process(x, p []float32, _ *Context) { m.process([2][]float32{x}, 1, p) }

func (m *multiband) ProcessStereo(l, r, p []float32, _ *Context) {
	m.process([2][]float32{l, r}, 2, p)
}

func (m *multiband) process(x [2][]float32, sides int, p []float32) {
	first := m.low.aim(p[0])
	m.high.aim(p[1])
	attack, release := pace(p[9]), pace(p[10])
	var parts [2][3]float32
	for i := range x[0] {
		moved := m.low.next()
		if m.high.next() || moved || first {
			first = false
			low, high := m.low.hz(), m.high.hz()
			m.sides[0].tune(low, high)
			m.sides[1].tune(low, high)
		}
		for s := range sides {
			parts[s] = m.sides[s].parts(x[s][i])
		}
		slope, wet := m.slope.next(1-1/p[8]), m.blended.next(p[11]/100)
		var out [2]float32
		for b := range m.cuts {
			// highs move faster than lows
			pace := float32(int(1) << b)
			over := decibels(louder(parts[0][b], parts[1][b])) - m.thresholds[b].next(p[2+2*b])
			cut := m.cuts[b].next(overshoot(over, slope, 6), min(attack*pace, 1), min(release*pace, 1))
			g := blend(1, fromDecibels(m.gains[b].next(p[3+2*b])-cut), wet)
			out[0] += g * parts[0][b]
			out[1] += g * parts[1][b]
		}
		for s := range sides {
			x[s][i] = out[s]
		}
	}
}

// threeBand parts the sound at two frequencies with Linkwitz-Riley crossovers
// of fourth order. The lows go through the phase of the upper one too, so
// that the parts add up flat.
type threeBand struct {
	a, b [3]signal.StateVariable
	turn signal.StateVariable
}

func (t *threeBand) tune(low, high float32) {
	t.a[0].Tune(low, math.Sqrt2/2)
	t.b[0].Tune(high, math.Sqrt2/2)
	for i := range t.a {
		t.a[i].Follow(&t.a[0])
		t.b[i].Follow(&t.b[0])
	}
	t.turn.Follow(&t.b[0])
}

func (t *threeBand) parts(x float32) (out [3]float32) {
	low, rest := part(&t.a, x)
	_, band, _ := t.turn.Process(low)
	out[0] = low - 2*math.Sqrt2*band
	out[1], out[2] = part(&t.b, rest)
	return out
}

func part(f *[3]signal.StateVariable, x float32) (float32, float32) {
	l, _, h := f[0].Process(x)
	l, _, _ = f[1].Process(l)
	_, _, h = f[2].Process(h)
	return l, h
}
