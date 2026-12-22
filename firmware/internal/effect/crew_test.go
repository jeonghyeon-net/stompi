package effect

import (
	"testing"
	"time"
)

// Several cores make the same sound as one, a block later for each more.
func TestCrew(t *testing.T) {
	chain := func() *Chain {
		c := &Chain{}
		for i, name := range []string{"compressor", "overdrive", "eq", "chorus", "phaser", "delay", "reverb", "level"} {
			k := Find(name)
			c.Slots = append(c.Slots, NewSlot(uint32(i+1), k, k.New(), true, nil))
		}
		for _, s := range c.Twins() {
			s.Twin = s.Kind.New()
		}
		return c
	}
	for stages := 1; stages <= most; stages++ {
		one, many := chain(), chain()
		for _, s := range many.Slots {
			s.cost = 100 * time.Microsecond
		}
		var c crew
		all := many.slowest(plan{stages: 1, from: [most + 1]int{0, 99, 99, 99}})
		c.take(many, many.plan(time.Duration(float64(all)/full/(float64(stages)-0.5))))
		if c.stages != stages {
			t.Fatalf("%d stages, not %d", c.stages, stages)
		}
		ctx, late := &Context{Tempo: 120}, (stages-1)*Frames
		for s := range stages { // which begins with the blocks that are not there yet
			for range s {
				var l, r [Frames]float32
				one.process(c.from[s], c.from[s+1], l[:], r[:], ctx, false)
			}
		}
		want := make([]float32, len(testSound)+late)
		for at := 0; at+Frames <= len(testSound); at += Frames {
			var l, r, r2 [Frames]float32
			copy(l[:], testSound[at:])
			one.Process(l[:], r2[:], ctx)
			copy(want[at+late:], l[:])
			copy(l[:], testSound[at:])
			if c.process(l[:], r[:], ctx); l != [Frames]float32(want[at:]) {
				t.Fatalf("differs with %d stages at frame %d", stages, at)
			}
		}
	}
}

type heavy struct{ gain }

func (heavy) memory(knob func(int) float32) int { return int(knob(0) * (1 << 20)) }

func TestFull(t *testing.T) {
	k := &Kind{Params: []Param{{Max: 4}}}
	one, maker := NewSlot(1, k, heavy{}, true, []float32{1.5}), NewSlot(2, &Kind{}, wide(sides{}), false, nil)
	two := NewSlot(3, k, heavy{}, false, []float32{1})
	one.quick, two.quick = 50*time.Microsecond, 100*time.Microsecond
	c := &Chain{Slots: []*Slot{one, two, maker}}
	if full := c.Full(); full != 2.5/4 {
		t.Errorf("2.5 MB are %v", full)
	}
	// behind a block that makes stereo, though it is off now, each needs a twin
	c.Slots = []*Slot{maker, one, two}
	if full := c.Full(); full != 5./4 {
		t.Errorf("5 MB are %v", full)
	}
	// more than three quarters of the time of a block, which no core can share
	one.Set(0, 0)
	two.Set(0, 0)
	two.quick = 300 * time.Microsecond
	if full := c.Full(); full < 1.19 || full > 1.21 {
		t.Errorf("600 µs in a slot are %v", full)
	}
}
