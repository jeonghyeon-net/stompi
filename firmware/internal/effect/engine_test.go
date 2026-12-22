package effect

import (
	"math"
	"testing"
)

// block makes a block of stereo frames of a sine, as the converters send.
func block(n int, phase *float64, amplitude float64) []int32 {
	b := make([]int32, 2*n)
	for i := range n {
		v := int32(amplitude * math.Sin(*phase) * (1 << 31))
		b[2*i], b[2*i+1] = v, v
		*phase += 2 * math.Pi * 440 / Rate
	}
	return b
}

// jumps returns the largest step between frames, as a fraction of full scale.
func jumps(blocks [][]int32) float64 {
	var last, most float64
	for _, b := range blocks {
		for i := 0; i < len(b); i += 2 {
			v := float64(b[i]) / (1 << 31)
			most, last = max(most, math.Abs(v-last)), v
		}
	}
	return most
}

type gain struct{}

func (gain) Process(x, p []float32, _ *Context) {
	for i := range x {
		x[i] *= p[0]
	}
}

var gainKind = &Kind{Name: "gain", Params: []Param{{Name: "gain", Min: 0, Max: 8, Default: 4}}}

func TestEngineDoesNotClick(t *testing.T) {
	e := NewEngine()
	slot := NewSlot(1, gainKind, gain{}, true, nil)
	e.Use(&Chain{Slots: []*Slot{slot}}, false)
	var phase float64
	var out [][]int32
	for i := range 200 {
		switch i {
		case 20:
			e.Bypass(true)
		case 40:
			e.Bypass(false)
		case 60:
			slot.Switch(false)
		case 80:
			slot.Switch(true)
		case 100:
			e.Use(&Chain{}, true)
		case 140:
			e.Mute(true)
		}
		b := block(Frames, &phase, 0.2)
		e.Run(b, func([]float32) {})
		out = append(out, b)
	}
	// a 440 Hz sine of 0.8 moves at most 0.046 a frame
	if j := jumps(out); j > 0.06 {
		t.Errorf("a jump of %.3f", j)
	}
	if last := out[len(out)-1]; last[0] != 0 {
		t.Errorf("muted, but %d", last[0])
	}
}

func TestEngineLimits(t *testing.T) {
	e := NewEngine()
	e.Use(&Chain{Slots: []*Slot{NewSlot(1, gainKind, gain{}, true, []float32{8})}}, false)
	var phase float64
	for range 10 {
		b := block(Frames, &phase, 0.9)
		e.Run(b, func([]float32) {})
		for _, v := range b {
			if v == math.MaxInt32 || v == math.MinInt32 {
				t.Fatal("clipped at full scale")
			}
		}
	}
}

type broken struct{}

func (broken) Process(x, _ []float32, _ *Context) {
	for i := range x {
		x[i] = float32(math.NaN())
	}
}

func TestEngineSilencesNaN(t *testing.T) {
	e := NewEngine()
	e.Use(&Chain{Slots: []*Slot{NewSlot(1, &Kind{Name: "broken"}, broken{}, true, nil)}}, false)
	var phase float64
	b := block(Frames, &phase, 0.5)
	e.Run(b, func([]float32) {})
	if e.Faults() != 1 {
		t.Errorf("%d faults", e.Faults())
	}
}

func TestEngineLoad(t *testing.T) {
	e := NewEngine()
	e.Use(&Chain{Slots: []*Slot{NewSlot(1, gainKind, gain{}, true, nil)}}, false)
	var phase float64
	for range 100 {
		e.Run(block(Frames, &phase, 0.1), func([]float32) {})
	}
	mean, most := e.Load()
	if mean <= 0 || most < mean || most > 1 {
		t.Errorf("load %v on average, %v at most", mean, most)
	}
}

func TestEngineMute(t *testing.T) {
	e := NewEngine()
	var phase float64
	loudest := func(n int) (most int32) {
		for range n {
			b := block(Frames, &phase, 0.5)
			e.Run(b, func([]float32) {})
			for _, v := range b {
				most = max(most, v, -v)
			}
		}
		return most
	}
	loudest(10)
	e.Mute(true)
	loudest(20) // the fade
	if m := loudest(10); m != 0 {
		t.Errorf("muted, the output still reaches %d", m)
	}
	e.Mute(false)
	loudest(20)
	if m := loudest(10); m < 1<<29 {
		t.Errorf("unmuted, the output only reaches %d", m)
	}
}
