package effect

import (
	"math"
	"testing"
	"time"
)

// spilling plays a second of guitar through a chain on some cores, then only what rings on: as
// the guitar stops, or as another chain takes its place that lets nothing through.
func spilling(plan plan, stops bool, seconds float64, slots ...*Slot) (engine *Engine, out [][]int32) {
	engine, phase := NewEngine(), 0.0
	engine.crew.take(&Chain{Slots: slots}, plan)
	for range Rate / Frames {
		engine.Run(block(Frames, &phase, 0.1), func([]float32) {})
	}
	if !stops {
		engine.Use(&Chain{Slots: []*Slot{made("level", -60)}, Follows: true}, true)
		engine.SetTempo(200)
	}
	for i := range int(seconds * Rate / Frames) {
		amplitude := 0.1
		if stops && i >= fade/Frames/2 {
			amplitude = 0
		}
		frames := block(Frames, &phase, amplitude)
		engine.Run(frames, func([]float32) {})
		out = append(out, frames)
	}
	return engine, out
}

// one has all slots on one core, and two those from the second on another.
func one(slots int) plan { return plan{1, [most + 1]int{0, slots, slots, slots}} }
func two(slots int) plan { return plan{2, [most + 1]int{0, 1, slots, slots}} }

func made(name string, values ...float32) *Slot {
	kind := Find(name)
	return NewSlot(1, kind, kind.New(), true, values)
}

// effectiveSide is the effective value of the left or the right.
func effectiveSide(blocks [][]int32, side int) float64 {
	var sum float64
	for _, block := range blocks {
		for i := side; i < len(block); i += 2 {
			sum += math.Pow(float64(block[i])/(1<<31), 2)
		}
	}
	return math.Sqrt(sum / float64(len(blocks)*Frames))
}

// humming is a block that plays by itself, as a loop does.
type humming struct{ phase float64 }

func (h *humming) Process(samples, _ []float32, _ *Context) {
	for i := range samples {
		samples[i] += float32(0.1 * math.Sin(h.phase))
		h.phase += 2 * math.Pi * 220 / Rate
	}
}

// The echoes of a preset ring on when another is loaded, as they do when the guitar stops, through
// all that follows them.
func TestSpill(t *testing.T) {
	for name, test := range map[string]struct {
		slots func() []*Slot
		plan  plan
		rings int
	}{
		"a delay":                 {func() []*Slot { return []*Slot{made("overdrive"), made("delay")} }, one(2), 1},
		"a delay on another core": {func() []*Slot { return []*Slot{made("overdrive"), made("delay")} }, two(2), 1},
		"a delay in time":         {func() []*Slot { return []*Slot{made("delay", 450, 5, 50, 50)} }, one(1), 1},
		"two sides":               {func() []*Slot { return []*Slot{made("ping-pong"), made("level", 6)} }, one(2), 2},
		"after two sides":         {func() []*Slot { return []*Slot{made("panner"), made("delay")} }, one(2), 1},
		"a delay in a reverb":     {func() []*Slot { return []*Slot{made("delay"), made("level", -6), made("reverb")} }, one(3), 3},
	} {
		_, alone := spilling(test.plan, true, 2, test.slots()...)
		engine, after := spilling(test.plan, false, 2, test.slots()...)
		if most, j := jumps(alone), jumps(after); j > 1.02*most {
			t.Errorf("%s: a jump of %.3f, where the guitar makes %.3f", name, j, most)
		}
		if got := len(engine.spill.Slots); got != test.rings {
			t.Errorf("%s: %d blocks ring on, not %d", name, got, test.rings)
		}
		const part = Rate / 10 / Frames
		for i := fade / Frames; i+part <= len(alone); i += part { // once the guitar is gone
			for side := range 2 {
				want, got := effectiveSide(alone[i:i+part], side), effectiveSide(after[i:i+part], side)
				if math.Abs(got-want) > 0.1*effective(alone) {
					t.Errorf("%s: after %d ms %.4f rings on at side %d, not %.4f", name, i*Frames*1000/Rate, got, side, want)
				}
			}
		}
	}
}

// What rings on ends by itself, or as the next chain leaves echoes of its own, and then lets go of
// its blocks. There is none where no core has time for it, or no echo would sound as it did.
func TestSpillEnds(t *testing.T) {
	if engine, _ := spilling(one(1), false, 35, made("delay")); engine.spill.rings || len(engine.spill.Slots) > 0 {
		t.Error("it still rings after 35 seconds")
	}
	engine, _ := spilling(two(2), false, 0.1, made("delay"), made("reverb"))
	if got := len(engine.spill.Slots); got != 1 {
		t.Errorf("%d blocks ring on from two cores, where the way between them is lost", got)
	}
	loop := NewSlot(2, &Kind{Name: "loop", Parameters: []Parameter{{Max: 1, Live: true}}}, &humming{}, true, nil)
	if _, out := spilling(one(2), false, 0.2, repeater(0), loop); effective(out[len(out)-20:]) > 1e-4 || jumps(out) > 0.03 {
		t.Errorf("the loop of a preset plays on in another: %.4f, %.4f", effective(out[len(out)-20:]), jumps(out))
	}
	hum := &Kind{Name: "hum"}
	if _, out := spilling(one(2), false, 0.2, NewSlot(2, hum, &humming{}, true, nil), made("delay", 450, 0, 0, 0)); effective(out[len(out)-20:]) > 1e-4 || jumps(out) > 0.03 {
		t.Errorf("what plays before a delay does not fade out: %.4f, %.4f", effective(out[len(out)-20:]), jumps(out))
	}
	engine, _ = spilling(one(1), false, 0.1, repeater(1))
	if !engine.spill.rings {
		t.Fatal("nothing rings on")
	}
	phase, out := 0.0, [][]int32{}
	for i := range Rate / Frames {
		if i == 10 {
			engine.Use(&Chain{Slots: []*Slot{made("level", -60), made("delay")}, Follows: true}, true)
		}
		if i == Rate/Frames/2 {
			engine.Use(&Chain{Slots: []*Slot{made("level", -60)}, Follows: true}, true)
		}
		frames := block(Frames, &phase, 0)
		engine.Run(frames, func([]float32) {})
		if out = append(out, frames); i == Rate/Frames/2-1 && effective(out[i-10:]) < 0.05 {
			t.Error("a preset without a sound of its own ended the echoes of the one before")
		}
	}
	// a 440 Hz sine of full scale moves at most 0.058 a frame
	if j, loud := jumps(out), effective(out[len(out)-10:]); j > 0.06 || loud > 0.001 {
		t.Errorf("a jump of %.3f, and %.4f at the end", j, loud)
	}

	for name, test := range map[string]struct {
		from int
		room time.Duration
		want int
	}{
		"with all": {0, time.Second, 1}, "on the last core": {2, time.Second, 3}, "in little time": {0, 30, 3}, "in no time": {0, 5, -1},
	} {
		chain := &Chain{Slots: []*Slot{made("level"), made("delay"), made("overdrive"), made("reverb"), made("level")}}
		for _, slot := range chain.Slots {
			slot.level, slot.cost = 1, 10
		}
		if got := chain.spills(test.from, test.room); got != test.want {
			t.Errorf("%s: rings on from %d, not %d", name, got, test.want)
		}
	}
}
