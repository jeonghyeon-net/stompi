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
		c.take(many, many.plan(1550*time.Microsecond/time.Duration(stages)))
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
