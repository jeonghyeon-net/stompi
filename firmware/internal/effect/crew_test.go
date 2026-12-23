package effect

import (
	"slices"
	"testing"
	"time"
)

// Several cores make the same sound as one, a block later for each more.
func TestCrew(t *testing.T) {
	chain := func() *Chain {
		made := &Chain{}
		for i, name := range []string{"compressor", "overdrive", "graphic-equalizer", "chorus", "phaser", "delay", "reverb", "level"} {
			kind := Find(name)
			made.Slots = append(made.Slots, NewSlot(uint32(i+1), kind, kind.New(), true, nil))
		}
		for _, slot := range made.Twins() {
			slot.Twin = slot.Kind.New()
		}
		return made
	}
	for stages := 1; stages <= most; stages++ {
		one, many := chain(), chain()
		for _, slot := range many.Slots {
			slot.cost = 100 * time.Microsecond
		}
		var crew crew
		all := many.slowest(plan{stages: 1, from: [most + 1]int{0, 99, 99, 99}})
		crew.take(many, many.plan(time.Duration(float64(all)/full/(float64(stages)-0.5))))
		if crew.stages != stages {
			t.Fatalf("%d stages, not %d", crew.stages, stages)
		}
		context, late := &Context{Tempo: 120}, (stages-1)*Frames
		for s := range stages { // which begins with the blocks that are not there yet
			for range s {
				var left, right [Frames]float32
				one.process(crew.from[s], crew.from[s+1], left[:], right[:], context, false)
			}
		}
		want := make([]float32, len(testSound)+late)
		for at := 0; at+Frames <= len(testSound); at += Frames {
			var left, right, r2 [Frames]float32
			copy(left[:], testSound[at:])
			one.Process(left[:], r2[:], context)
			copy(want[at+late:], left[:])
			copy(left[:], testSound[at:])
			if crew.process(left[:], right[:], context); left != [Frames]float32(want[at:]) {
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
	kind := &Kind{Parameters: []Parameter{{Max: 4}}}
	one, maker := NewSlot(1, kind, heavy{}, true, []float32{1.5}), NewSlot(2, &Kind{}, wide(sides{}), false, nil)
	two := NewSlot(3, kind, heavy{}, false, []float32{1})
	one.quick, two.quick = 50*time.Microsecond, 100*time.Microsecond
	chain := &Chain{Slots: []*Slot{one, two, maker}}
	if full := chain.Full(); full != float32(5<<19+2*apiece)/caches {
		t.Errorf("2.5 MB are %v", full)
	}
	// behind a block that makes stereo, though it is off now, each needs a twin
	chain.Slots = []*Slot{maker, one, two}
	if full := chain.Full(); full != float32(5<<20+4*apiece)/caches {
		t.Errorf("5 MB are %v", full)
	}
	// more than three quarters of the time of a block, which no core can share
	one.Set(0, 0)
	two.Set(0, 0)
	two.quick = 300 * time.Microsecond
	if full := chain.Full(); full < 1.19 || full > 1.21 {
		t.Errorf("600 µs in a slot are %v", full)
	}
}

// slow takes a while for each block, and notes which one it was.
type slow struct {
	name   int
	blocks *[]int
}

func (s slow) Process(samples, _ []float32, _ *Context) {
	for start := time.Now(); time.Since(start) < 150*time.Microsecond; {
	}
	*s.blocks = append(*s.blocks, s.name)
	for i := range samples {
		samples[i] += 0.01
	}
}

// Before a chain sounds, its new blocks play once in silence, in order and only
// so many at a time that no block comes too late.
func TestRehearsal(t *testing.T) {
	var played []int
	slot := func(name int, on bool, group string) *Slot {
		made := NewSlot(uint32(name), &Kind{Group: group}, slow{name, &played}, on, nil)
		made.cost = time.Microsecond
		return made
	}
	engine := NewEngine()
	first := &Chain{Slots: []*Slot{slot(1, true, "")}}
	engine.Use(first, true)
	run := func() (loudest int32) {
		played = played[:0]
		frames := make([]int32, 2*Frames)
		engine.Run(frames, func([]float32) {})
		for _, v := range frames {
			loudest = max(loudest, v)
		}
		return loudest
	}
	for run() == 0 || engine.level < 1 {
	}
	// a delay that is off rests, and other blocks go on listening
	engine.Use(&Chain{Slots: []*Slot{first.Slots[0], slot(2, true, ""), slot(3, true, "delay"), slot(4, false, "delay"), slot(5, false, ""), slot(6, true, "")}}, true)
	for engine.crew.chain == first {
		run()
	}
	all := slices.Clone(played)
	for engine.crew.cold {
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
	chain := &Chain{}
	for i := range 6 {
		slot := NewSlot(uint32(i+1), &Kind{Parameters: []Parameter{{Max: 4}}}, heavy{}, true, []float32{0.25})
		slot.cost = 100 * time.Microsecond
		chain.Slots = append(chain.Slots, slot)
	}
	chain.remember()
	fetch := func(stages int) (numbers []int) {
		var crew crew
		crew.take(chain, chain.plan(time.Duration(600/full/(float64(stages)-0.5))*time.Microsecond))
		if crew.cold = true; crew.stages != stages {
			t.Fatalf("%d stages, not %d", crew.stages, stages)
		}
		crew.frames = Frames
		for s := range stages {
			for i := crew.next(s); i >= 0; i = crew.next(s) {
				before := chain.Slots[i].touched
				if crew.rehearse(s); chain.Slots[i].touched <= before && chain.Slots[i].home != s+1 {
					t.Fatalf("slot %d does not get on", i)
				}
			}
		}
		for _, slot := range chain.Slots {
			numbers = append(numbers, slot.home)
		}
		return numbers
	}
	if homes := fetch(1); !slices.Equal(homes, []int{1, 1, 1, 1, 1, 1}) || chain.heavy() {
		t.Errorf("one core has %v", homes)
	}
	if homes := fetch(3); !slices.Equal(homes, []int{1, 1, 2, 2, 3, 3}) {
		t.Errorf("three cores have %v", homes)
	}
}
