package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	threshold := func(name, title string, normal float32) Parameter {
		return Parameter{Name: name, Title: title, Unit: "dB", Min: -60, Max: -10, Default: normal}
	}
	gain := func(name, title string, normal float32) Parameter {
		return Parameter{Name: name, Title: title, Unit: "dB", Min: -12, Max: 24, Default: normal}
	}
	register(&Kind{Name: "multi-band-compressor", Title: "Multi-Band Compressor", Group: "dynamics",
		About: "Deep even lows and glassy highs, each pressed flat on its own",
		New:   func() Block { return &multiBand{} },
		Parameters: []Parameter{
			{Name: "low", Title: "Low crossover", Unit: "Hz", Min: 60, Max: 600, Default: 200, Log: true},
			{Name: "high", Title: "High crossover", Unit: "Hz", Min: 600, Max: 10000, Default: 2200, Log: true},
			threshold("threshold1", "Low threshold", -45), gain("gain1", "Low gain", 20),
			threshold("threshold2", "Middle threshold", -45), gain("gain2", "Middle gain", 11),
			threshold("threshold3", "High threshold", -55), gain("gain3", "High gain", 21),
			{Name: "ratio", Title: "Ratio", Min: 1, Max: 20, Default: 6, Log: true},
			{Name: "attack", Title: "Attack", Unit: "ms", Min: 0.5, Max: 500, Default: 3, Log: true},
			{Name: "release", Title: "Release", Unit: "ms", Min: 20, Max: 5000, Default: 150, Log: true},
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// multiBand compresses the lows, the middles and the highs each on its own, so
// that a low string does not duck the shine of the high ones.
type multiBand struct {
	sides          [2]threeBand
	low, high      glide
	cuts           [3]detector
	thresholds     [3]ease
	gains          [3]ease
	slope, blended ease
	pump           pump
	player         player
}

func (m *multiBand) Process(samples, knobs []float32, _ *Context) {
	m.process([2][]float32{samples}, 1, knobs)
}

func (m *multiBand) ProcessStereo(left, right, knobs []float32, _ *Context) {
	m.process([2][]float32{left, right}, 2, knobs)
}

func (m *multiBand) process(sides [2][]float32, count int, knobs []float32) {
	first := m.low.aim(knobs[0])
	m.high.aim(knobs[1])
	attack, release := pace(knobs[9]), pace(knobs[10])
	knock, lift := pace(min(10+4*knobs[9], 90)), min(0.35+0.1*signal.Log2(knobs[9]), 0.75)
	press := 6 + 1.5*max(signal.Log2(knobs[10]/150), 0)
	var parts [2][3]float32
	for i := range sides[0] {
		moved := m.low.next()
		if m.high.next() || moved || first {
			first = false
			low, high := m.low.frequency(), m.high.frequency()
			m.sides[0].tune(low, high)
			m.sides[1].tune(low, high)
		}
		for s := range count {
			parts[s] = m.sides[s].parts(sides[s][i])
		}
		open, pressed := m.pump.next(sides[0][i], sides[count-1][i], knock, release)
		slope, wet := m.slope.next(1-1/knobs[8]), m.blended.next(knobs[11]/100)*m.player.next(sides[0][i], sides[count-1][i])
		var out [2]float32
		for b := range m.cuts {
			// highs move faster than lows
			pace := float32(int(1) << b)
			over := decibels(louder(parts[0][b], parts[1][b])) - m.thresholds[b].next(knobs[2+2*b])
			cut := m.cuts[b].next(overshoot(over, slope, 6), min(attack*pace, 1), min(release*pace, 1))
			cut = (cut + press*pressed*slope) * (1 - lift*open)
			g := fromDecibels(m.gains[b].next(knobs[3+2*b]) - cut)
			out[0] += g * parts[0][b]
			out[1] += g * parts[1][b]
		}
		for s := range count {
			sides[s][i] = blend(parts[s][0]+parts[s][1]+parts[s][2], roof(out[s]), wet)
		}
	}
}

// threeBand parts the sound at two frequencies with Linkwitz-Riley crossovers
// of fourth order. The lows go through the phase of the upper one too, so
// that the parts add up flat.
type threeBand struct {
	lower, upper [3]signal.StateVariable
	turn         signal.StateVariable
}

func (t *threeBand) tune(low, high float32) {
	t.lower[0].Tune(low, math.Sqrt2/2)
	t.upper[0].Tune(high, math.Sqrt2/2)
	for i := range t.lower {
		t.lower[i].Follow(&t.lower[0])
		t.upper[i].Follow(&t.upper[0])
	}
	t.turn.Follow(&t.upper[0])
}

func (t *threeBand) parts(sample float32) (out [3]float32) {
	low, rest := part(&t.lower, sample)
	_, band, _ := t.turn.Process(low)
	out[0] = low - 2*math.Sqrt2*band
	out[1], out[2] = part(&t.upper, rest)
	return out
}

func part(filters *[3]signal.StateVariable, sample float32) (float32, float32) {
	l, _, h := filters[0].Process(sample)
	l, _, _ = filters[1].Process(l)
	_, _, h = filters[2].Process(h)
	return l, h
}
