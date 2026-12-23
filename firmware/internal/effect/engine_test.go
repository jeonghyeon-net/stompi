package effect

import (
	"math"
	"runtime"
	"testing"
	"time"
)

// block makes a block of stereo frames of a sine, as the converters send.
func block(count int, phase *float64, amplitude float64) []int32 {
	frames := make([]int32, 2*count)
	for i := range count {
		v := int32(amplitude * math.Sin(*phase) * (1 << 31))
		frames[2*i], frames[2*i+1] = v, v
		*phase += 2 * math.Pi * 440 / Rate
	}
	return frames
}

// jumps returns the largest step between frames, as a fraction of full scale.
func jumps(blocks [][]int32) float64 {
	var last, most float64
	for _, block := range blocks {
		for i := 0; i < len(block); i += 2 {
			v := float64(block[i]) / (1 << 31)
			most, last = max(most, math.Abs(v-last)), v
		}
	}
	return most
}

type gain struct{}

func (gain) Process(samples, knobs []float32, _ *Context) {
	for i := range samples {
		samples[i] *= knobs[0]
	}
}

var gainKind = &Kind{Name: "gain", Parameters: []Parameter{{Name: "gain", Min: 0, Max: 8, Default: 4}}}

func TestEngineDoesNotClick(t *testing.T) {
	engine := NewEngine()
	slot := NewSlot(1, gainKind, gain{}, true, nil)
	engine.Use(&Chain{Slots: []*Slot{slot}}, false)
	var phase float64
	var out [][]int32
	for i := range 200 {
		switch i {
		case 20:
			engine.Bypass(true)
		case 40:
			engine.Bypass(false)
		case 60:
			slot.Switch(false)
		case 80:
			slot.Switch(true)
		case 100:
			engine.Use(&Chain{}, true)
		case 140:
			engine.Mute(true)
		}
		frames := block(Frames, &phase, 0.2)
		engine.Run(frames, func([]float32) {})
		out = append(out, frames)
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
	engine := NewEngine()
	engine.Use(&Chain{Slots: []*Slot{NewSlot(1, gainKind, gain{}, true, []float32{8})}}, false)
	var phase float64
	for range 10 {
		frames := block(Frames, &phase, 0.9)
		engine.Run(frames, func([]float32) {})
		for _, v := range frames {
			if v == math.MaxInt32 || v == math.MinInt32 {
				t.Fatal("clipped at full scale")
			}
		}
	}
}

type broken struct{}

func (broken) Process(samples, _ []float32, _ *Context) {
	for i := range samples {
		samples[i] = float32(math.NaN())
	}
}

func TestEngineSilencesNaN(t *testing.T) {
	engine := NewEngine()
	engine.Use(&Chain{Slots: []*Slot{NewSlot(1, &Kind{Name: "broken"}, broken{}, true, nil)}}, false)
	var phase float64
	for range listening/Frames + 1 { // until it is heard
		engine.Run(block(Frames, &phase, 0.5), func([]float32) {})
	}
	if engine.Faults() != 1 {
		t.Errorf("%d faults", engine.Faults())
	}
}

func TestEngineLoad(t *testing.T) {
	engine := NewEngine()
	engine.Use(&Chain{Slots: []*Slot{NewSlot(1, gainKind, gain{}, true, nil)}}, false)
	var phase float64
	for range 100 {
		engine.Run(block(Frames, &phase, 0.1), func([]float32) {})
	}
	mean, most := engine.Load()
	if mean <= 0 || most < mean || most > 1 {
		t.Errorf("load %v on average, %v at most", mean, most)
	}
}

func TestEngineSilence(t *testing.T) {
	engine := NewEngine()
	run := func(blocks int, amplitude float64) {
		var phase float64
		for range blocks {
			engine.Run(block(Frames, &phase, amplitude), func([]float32) {})
		}
	}
	if run(Rate/Frames, 0.001); engine.Silence() != time.Second {
		t.Errorf("a second of hum is %v of silence", engine.Silence())
	}
	if run(2, 0.1); engine.Silence() != 0 {
		t.Errorf("a note is %v of silence", engine.Silence())
	}
	engine.Use(&Chain{Slots: []*Slot{NewSlot(1, &Kind{}, drone{}, true, nil)}}, false)
	if run(Rate/Frames, 0); engine.Silence() != 0 {
		t.Errorf("a drone is %v of silence", engine.Silence())
	}
}

type drone struct{}

func (drone) Process(samples, _ []float32, _ *Context) {
	for i := range samples {
		samples[i] = 0.1
	}
}

func TestEngineMute(t *testing.T) {
	engine := NewEngine()
	var phase float64
	loudest := func(blocks int) (most int32) {
		for range blocks {
			frames := block(Frames, &phase, 0.5)
			engine.Run(frames, func([]float32) {})
			for _, v := range frames {
				most = max(most, v, -v)
			}
		}
		return most
	}
	loudest(10)
	engine.Mute(true)
	loudest(20) // the fade
	if m := loudest(10); m != 0 {
		t.Errorf("muted, the output still reaches %d", m)
	}
	engine.Mute(false)
	loudest(20)
	if m := loudest(10); m < 1<<29 {
		t.Errorf("with the mute off, the output only reaches %d", m)
	}
}

// Once a chain plays, neither the audio loop nor its helpers make garbage,
// whatever the blocks are.
func TestEngineDoesNotAllocate(t *testing.T) {
	kinds := Kinds()
	for first := 0; first < len(kinds); first += 6 {
		chain := &Chain{}
		for i, kind := range kinds[first:min(first+6, len(kinds))] {
			slot := NewSlot(uint32(i+1), kind, kind.New(), true, nil)
			slot.cost = 200 * time.Microsecond // so that several cores work on it
			chain.Slots = append(chain.Slots, slot)
		}
		for _, slot := range chain.Twins() {
			slot.Twin = slot.Kind.New()
		}
		engine := NewEngine()
		engine.Use(chain, false)
		var phase float64
		frames, listen := block(Frames, &phase, 0.2), func([]float32) {}
		for range 100 {
			engine.Run(frames, listen)
		}
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		for range 500 {
			engine.Run(frames, listen)
		}
		runtime.ReadMemStats(&after)
		if n := after.Mallocs - before.Mallocs; n > 50 { // the runtime makes a few
			t.Errorf("%d allocations in 500 blocks of %s to %s", n, chain.Slots[0].Kind.Name, chain.Slots[len(chain.Slots)-1].Kind.Name)
		}
		engine.crew.take(&Chain{}, plan{stages: 1}) // the helpers may go
	}
}
