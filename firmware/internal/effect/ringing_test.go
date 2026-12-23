package effect

import (
	"math"
	"slices"
	"testing"
	"time"
)

// repeatingBlock is a delay of 100 ms that repeats what it hears for ever, a little softer each time.
type repeatingBlock struct {
	line [Rate / 10]float32
	at   int
	keep float32
}

func (e *repeatingBlock) Process(samples, _ []float32, _ *Context) {
	for i, in := range samples {
		old := e.line[e.at]
		e.line[e.at] = in + e.keep*old
		e.at = (e.at + 1) % len(e.line)
		samples[i] = in + old
	}
}

func repeater(keep float32) *Slot {
	return NewSlot(1, &Kind{Name: "echoes", Group: "delay"}, &repeatingBlock{keep: keep}, true, nil)
}

// A block with echoes that goes off lets them ring on, and leaves the guitar alone.
func TestTail(t *testing.T) {
	slot, engine := repeater(0.7), NewEngine()
	engine.Use(&Chain{Slots: []*Slot{slot}}, false)
	var phase float64
	play := func(seconds, amplitude float64) (out [][]int32) {
		for range int(seconds * Rate / Frames) {
			frames := block(Frames, &phase, amplitude)
			engine.Run(frames, func([]float32) {})
			out = append(out, frames)
		}
		return out
	}
	play(0.5, 0.05)
	slot.Switch(false)
	if j := jumps(play(0.05, 0.05)); j > 0.02 {
		t.Errorf("a jump of %.3f when it goes off", j)
	}
	if loud := effective(play(0.1, 0)); loud < 0.01 {
		t.Errorf("the echoes are at %.4f after it went off", loud)
	}
	play(1, 0.05)
	if loud := effective(play(0.1, 0.05)); math.Abs(loud-0.05/math.Sqrt2) > 0.002 {
		t.Errorf("the guitar is at %.4f", loud)
	}
	if play(16, 0); !slot.Gone() {
		t.Error("it still works after its echoes")
	}
	slot.Switch(true)
	if loud := effective(play(0.2, 0)); loud > 1e-4 {
		t.Errorf("old echoes at %.4f when it comes back", loud)
	}
}

// Echoes ring on as they were when the scene that turns their block off also has other
// knobs for it. These count once it is on again, in the middle of the echoes or later.
func TestTailKeepsItsKnobs(t *testing.T) {
	kind := Find("delay")
	knob := func(name string) int {
		return slices.IndexFunc(kind.Parameters, func(parameter Parameter) bool { return parameter.Name == name })
	}
	play := func(slot *Slot, phase *float64, seconds float64, amplitude float64) (out []float32) {
		chain, context := &Chain{Slots: []*Slot{slot}}, &Context{Tempo: 120}
		for range int(seconds * Rate / Frames) {
			left, right := make([]float32, Frames), make([]float32, Frames)
			for i := range left {
				left[i] = float32(amplitude * math.Sin(*phase))
				*phase += 2 * math.Pi * 440 / Rate
			}
			chain.Process(left, right, context)
			out = append(out, left...)
		}
		return out
	}
	tail := func(change bool) (out []float32, slot *Slot) {
		slot = NewSlot(1, kind, kind.New(), true, nil)
		slot.Set(knob("mix"), 80)
		slot.Set(knob("time"), 600)
		slot.Set(knob("feedback"), 60)
		phase := 0.0
		play(slot, &phase, 2, 0.2)
		slot.Switch(false)
		if change {
			slot.Move(knob("mix"), 30, 20*time.Millisecond)
			slot.Move(knob("time"), 350, 20*time.Millisecond)
			slot.Set(knob("feedback"), 10)
		}
		return play(slot, &phase, 3, 0), slot
	}
	still, _ := tail(false)
	moved, slot := tail(true)
	if !slices.Equal(still, moved) {
		t.Error("the echoes follow knobs that were turned after their block went off")
	}
	phase := 0.0
	slot.Switch(true)
	play(slot, &phase, 0.1, 0)
	if at := slot.values[knob("time")]; at != 350 {
		t.Errorf("on again its time is %v", at)
	}
	slot.Switch(false)
	slot.Set(knob("time"), 200)
	play(slot, &phase, 25, 0)
	slot.Switch(true)
	if play(slot, &phase, 0.001, 0); !slot.playing || slot.values[knob("time")] != 200 {
		t.Errorf("after its rest its time is %v", slot.values[knob("time")])
	}
}

// One that never ends fades out after half a minute, without a click.
func TestTailEnds(t *testing.T) {
	slot, engine := repeater(1), NewEngine()
	engine.Use(&Chain{Slots: []*Slot{slot}}, false)
	var phase float64
	var out [][]int32
	for i := range 33 * Rate / Frames {
		if i == Rate/20/Frames {
			slot.Switch(false)
		}
		amplitude := 0.05
		if i > Rate/10/Frames {
			amplitude = 0
		}
		frames := block(Frames, &phase, amplitude)
		engine.Run(frames, func([]float32) {})
		if i > Rate/Frames {
			out = append(out, frames)
		}
	}
	if j := jumps(out); !slot.Gone() || j > 0.01 {
		t.Errorf("gone: %v, a jump of %.3f", slot.Gone(), j)
	}
}

// A block that leaves the chain takes its echoes with it, but does not click.
func TestCut(t *testing.T) {
	slot, engine := repeater(0.9), NewEngine()
	engine.Use(&Chain{Slots: []*Slot{slot}}, false)
	var phase float64
	var out [][]int32
	for i := range 400 {
		switch i {
		case 200:
			slot.Switch(false)
		case 300:
			slot.Cut()
		case 320:
			if !slot.Gone() {
				t.Error("still there 13 ms after the cut")
			}
			engine.Use(&Chain{}, false)
		}
		frames := block(Frames, &phase, 0.05)
		engine.Run(frames, func([]float32) {})
		out = append(out, frames)
	}
	if j := jumps(out); j > 0.03 {
		t.Errorf("a jump of %.3f", j)
	}
}

// All echoes and reverbs leave the guitar alone while they are off, and go to rest.
func TestTailsOfAllKinds(t *testing.T) {
	for _, kind := range Kinds() {
		if !kind.ringsOn() {
			continue
		}
		slot := NewSlot(1, kind, kind.New(), true, nil)
		chain := &Chain{Slots: []*Slot{slot}}
		context := &Context{Tempo: 120}
		left, right := make([]float32, Frames), make([]float32, Frames)
		seed := uint32(1)
		play := func(seconds float64, amplitude float32) (difference float32) {
			for range int(seconds * Rate / Frames) {
				var in [Frames]float32
				for i := range in {
					seed = seed*1664525 + 1013904223
					in[i] = amplitude * float32(int32(seed)) / (1 << 31)
				}
				copy(left, in[:])
				chain.Process(left, right, context)
				for i := range in {
					difference = max(difference, left[i]-in[i], in[i]-left[i])
				}
			}
			return difference
		}
		play(0.5, 0.1)
		slot.Switch(false)
		play(31.5, 0)
		if difference := play(0.1, 0.1); !slot.Gone() || difference != 0 {
			t.Errorf("%s: gone %v, and the guitar is changed by %v", kind.Name, slot.Gone(), difference)
		}
	}
}

// Move walks there in the time it was given, and in ratios for a frequency.
func TestMove(t *testing.T) {
	kind := &Kind{Name: "gain", Parameters: []Parameter{
		{Name: "gain", Max: 8, Default: 1}, {Name: "frequency", Min: 100, Max: 10000, Default: 100, Log: true},
		{Name: "mode", Max: 2, Choices: []string{"one", "two", "three"}}}}
	slot := NewSlot(1, kind, gain{}, true, nil)
	chain := &Chain{Slots: []*Slot{slot}}
	left, right := make([]float32, 480), make([]float32, 480)
	chain.Process(left[:32], right[:32], &Context{})
	slot.Move(0, 3, 20*time.Millisecond)
	slot.Move(1, 10000, 20*time.Millisecond)
	slot.Move(2, 1.8, 20*time.Millisecond)
	for range 15 {
		chain.Process(left[:32], right[:32], &Context{})
	}
	if v := slot.values; math.Abs(float64(v[0]-2)) > 0.01 || math.Abs(float64(v[1]-1000)) > 10 || v[2] != 2 {
		t.Errorf("half way at %v", v)
	}
	for range 16 {
		chain.Process(left[:32], right[:32], &Context{})
	}
	if v := slot.values; v[0] != 3 || v[1] != 10000 {
		t.Errorf("at the end at %v", v)
	}
	slot.Move(0, 1, time.Second)
	chain.Process(left[:32], right[:32], &Context{})
	slot.Set(0, 5)
	chain.Process(left[:32], right[:32], &Context{})
	if slot.values[0] != 5 {
		t.Errorf("Set leads to %v", slot.values[0])
	}
}

// The volume by foot goes to nothing and back without a click, and a flood of
// moves makes no garbage.
func TestVolume(t *testing.T) {
	slot, engine := NewSlot(1, gainKind, gain{}, true, []float32{1}), NewEngine()
	engine.Use(&Chain{Slots: []*Slot{slot}}, false)
	var phase float64
	run := func(blocks int) (out [][]int32) {
		for range blocks {
			frames := block(Frames, &phase, 0.2)
			engine.Run(frames, func([]float32) {})
			out = append(out, frames)
		}
		return out
	}
	before := run(50)
	engine.SetVolume(0, 25*time.Millisecond)
	if j := jumps(append(before, run(300)...)); j > 0.02 {
		t.Errorf("a jump of %.3f", j)
	}
	if loud := effective(run(20)); loud > 1e-5 {
		t.Errorf("at the heel it is still %v loud", loud)
	}
	engine.SetVolume(1, 25*time.Millisecond)
	run(300)
	if loud := effective(run(20)); loud < 0.13 {
		t.Errorf("at the toe it is only %v loud", loud)
	}
	at, frames := float32(0), block(Frames, &phase, 0.2)
	if n := testing.AllocsPerRun(1000, func() {
		at = 1 - at
		slot.Move(0, 1+at, 25*time.Millisecond)
		engine.SetVolume(1-at/2, 25*time.Millisecond)
		engine.Run(frames, func([]float32) {})
	}); n != 0 {
		t.Errorf("%v allocations a block", n)
	}
}

// effective is the effective level of the left side.
func effective(blocks [][]int32) float64 {
	var sum float64
	count := 0
	for _, block := range blocks {
		for i := 0; i < len(block); i += 2 {
			v := float64(block[i]) / (1 << 31)
			sum += v * v
			count++
		}
	}
	return math.Sqrt(sum / float64(count))
}

// No delay or reverb gets louder by being turned off, neither under a chord that is held
// nor right after a stroke, when some make room for the player.
func TestTurningOffIsNoLouder(t *testing.T) {
	const off, end = 6*Rate + 3*Rate/20, 9 * Rate
	held, struck := make([]float32, end), []float32{}
	(&heldChord{}).next(held)
	for len(struck) < end {
		struck = append(struck, strum(0.5, 110, 164.8, 220)...)
	}
	for i := range struck {
		struck[i] *= 0.2
	}
	for name := range slotsOf(t) {
		if !Find(name).ringsOn() {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for what, in := range map[string][]float32{"held": held, "struck": struck[:end]} {
				slot := slotsOf(t)[name]
				slot.Set(knobIndex(slot.Kind, "mix"), 100)
				chain, left, right := &Chain{Slots: []*Slot{slot}}, slices.Clone(in), slices.Clone(in)
				for i := 0; i+Frames <= end; i += Frames {
					slot.Switch(i < off)
					chain.Process(left[i:i+Frames], right[i:i+Frames], &Context{Tempo: 120})
				}
				after := left[off+2*fade:]
				for i := range after { // without the guitar
					after[i] -= in[off+2*fade+i]
				}
				loudest := func(samples []float32) (most float64) {
					for i := 0; i+Rate/10 <= len(samples); i += Rate / 100 {
						most = max(most, energy(samples[i:i+Rate/10], 0, 0.1))
					}
					return most + 1e-9
				}
				louder := 10 * math.Log10(loudest(after)/loudest(left[off-2*Rate:off]))
				if louder > 2 {
					t.Errorf("%s: turned off it gets %.1f dB louder", what, louder)
				}
			}
		})
	}
}
