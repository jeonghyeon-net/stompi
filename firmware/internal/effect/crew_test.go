package effect

import (
	"slices"
	"testing"
	"time"
)

// Several cores make the same sound as one, a block later for each more.
func TestCrew(t *testing.T) {
	chain := func() *Chain {
		c := &Chain{}
		for i, name := range []string{"compressor", "overdrive", "graphic-equalizer", "chorus", "phaser", "delay", "reverb", "level"} {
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

func (heavy) memory(knob func(int) float32) [][]float32 {
	return [][]float32{make([]float32, int(knob(0)*(1<<18)))}
}

func TestFull(t *testing.T) {
	k := &Kind{Params: []Param{{Max: 4}}}
	one, maker := NewSlot(1, k, heavy{}, true, []float32{1.5}), NewSlot(2, &Kind{}, wide(sides{}), false, nil)
	two := NewSlot(3, k, heavy{}, false, []float32{1})
	one.quick, two.quick = 50*time.Microsecond, 100*time.Microsecond
	c := &Chain{Slots: []*Slot{one, two, maker}}
	if full := c.Full(); full != 2.5/3.75 {
		t.Errorf("2.5 MB are %v", full)
	}
	// behind a block that makes stereo, though it is off now, each needs a twin
	c.Slots = []*Slot{maker, one, two}
	if full := c.Full(); full != 5./3.75 {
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

// slow takes a while for each block, and notes which one it was.
type slow struct {
	name   int
	blocks *[]int
}

func (s slow) Process(x, _ []float32, _ *Context) {
	for start := time.Now(); time.Since(start) < 150*time.Microsecond; {
	}
	*s.blocks = append(*s.blocks, s.name)
	for i := range x {
		x[i] += 0.01
	}
}

// Before a chain sounds, its new blocks play once in silence, in order and only
// so many at a time that no block comes too late.
func TestRehearsal(t *testing.T) {
	var played []int
	slot := func(name int, on bool) *Slot {
		s := NewSlot(uint32(name), &Kind{}, slow{name, &played}, on, nil)
		s.cost = time.Microsecond
		return s
	}
	e := NewEngine()
	first := &Chain{Slots: []*Slot{slot(1, true)}}
	e.Use(first, true)
	run := func() (loudest int32) {
		played = played[:0]
		b := make([]int32, 2*Frames)
		e.Run(b, func([]float32) {})
		for _, v := range b {
			loudest = max(loudest, v)
		}
		return loudest
	}
	for run() == 0 || e.level < 1 {
	}
	e.Use(&Chain{Slots: []*Slot{first.Slots[0], slot(2, true), slot(3, true), slot(4, false), slot(5, true), slot(6, true)}}, true)
	for e.crew.chain == first {
		run()
	}
	all := slices.Clone(played)
	for e.crew.cold {
		if loudest := run(); loudest > 0 || len(played) > 2 {
			t.Errorf("%v played in a block, as loud as %d", played, loudest)
		}
		all = append(all, played...)
	}
	if !slices.Equal(all, []int{2, 3, 5, 6}) {
		t.Errorf("%v played in silence", all)
	}
	if run(); !slices.Equal(played, []int{1, 2, 3, 5, 6}) {
		t.Errorf("then played %v", played)
	}
}

// Each core fetches the memory of its own slots, and that of slots which it had
// already is left alone.
func TestFetch(t *testing.T) {
	c := &Chain{}
	for i := range 6 {
		s := NewSlot(uint32(i+1), &Kind{Params: []Param{{Max: 4}}}, heavy{}, true, []float32{0.25})
		s.cost = 100 * time.Microsecond
		c.Slots = append(c.Slots, s)
	}
	c.remember()
	fetch := func(stages int) (numbers []int) {
		var crew crew
		crew.take(c, c.plan(time.Duration(600/full/(float64(stages)-0.5))*time.Microsecond))
		if crew.cold = true; crew.stages != stages {
			t.Fatalf("%d stages, not %d", crew.stages, stages)
		}
		crew.n = Frames
		for s := range stages {
			for i := crew.next(s); i >= 0; i = crew.next(s) {
				before := c.Slots[i].touched
				if crew.rehearse(s); c.Slots[i].touched <= before && c.Slots[i].home != s+1 {
					t.Fatalf("slot %d does not get on", i)
				}
			}
		}
		for _, s := range c.Slots {
			numbers = append(numbers, s.home)
		}
		return numbers
	}
	if homes := fetch(1); !slices.Equal(homes, []int{1, 1, 1, 1, 1, 1}) || c.heavy() {
		t.Errorf("one core has %v", homes)
	}
	if homes := fetch(3); !slices.Equal(homes, []int{1, 1, 2, 2, 3, 3}) {
		t.Errorf("three cores have %v", homes)
	}
}
