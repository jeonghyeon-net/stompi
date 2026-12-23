package effect

import (
	"runtime"
	"runtime/debug"
	"slices"
	"testing"
)

func live() int {
	var memory runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&memory)
	return int(memory.HeapAlloc)
}

// Sixteen reverbs with the same half a minute share what they can, and take what
// Held says before they are made, also when a knob makes them longer.
func TestHeld(t *testing.T) {
	const budget = 1 << 30
	defer debug.SetMemoryLimit(debug.SetMemoryLimit(4 * budget))
	kind := Find("impulse-response-reverb")
	file := interleave(roomResponse(48000, 30, 1), roomResponse(48000, 30, 2), 48000)
	before := live()
	chain := &Chain{}
	for i := range 16 {
		chain.Slots = append(chain.Slots, NewSlot(uint32(i+1), kind, load(t, kind.Name, file), true, nil))
	}
	compare := func(most int) {
		t.Helper()
		said, taken := int(Held(chain)*budget), live()-before
		t.Logf("%d MB, %d said", taken>>20, said>>20)
		if taken > most || taken > said*21/20 || said > taken*21/20 {
			t.Errorf("%d MB are held, %d said", taken>>20, said>>20)
		}
	}
	loaded, said := live()-before, Held(chain)
	for _, slot := range chain.Slots {
		slot.Warm()
	}
	if loaded > 14<<20 || Held(chain) != said {
		t.Errorf("%d MB before they play, said %v and then %v", loaded>>20, said, Held(chain))
	}
	compare(440 << 20)
	block := chain.Slots[0].Block
	chain.Slots = slices.Clone(chain.Slots[:1])
	left, right := make([]float32, Frames), make([]float32, Frames)
	turn := func(size float32) {
		chain.Slots[0].Set(2, size)
		for range 2 {
			for range 3 * 16384 / Frames { // until the longest partitions have gone over
				chain.Process(left, right, &Context{Tempo: 120})
			}
			ready(block)
		}
		for range 3 * 16384 / Frames {
			chain.Process(left, right, &Context{Tempo: 120})
		}
	}
	turn(200)
	compare(120 << 20)
	turn(100)
	compare(62 << 20)
	runtime.KeepAlive(chain)
	runtime.KeepAlive(file)
}

// A second response counts too.
func TestHeldPair(t *testing.T) {
	file, other := encode(roomResponse(48000, 1, 1), 48000, 3, 32, 1, false), encode(roomResponse(48000, 1, 2), 48000, 3, 32, 1, false)
	kind := Find("impulse-response")
	chain := &Chain{Slots: []*Slot{NewSlot(1, kind, load(t, kind.Name, file), true, nil)}}
	alone := Held(chain)
	if err := chain.Slots[0].Block.(Pair).LoadSecond("other.wav", other); err != nil {
		t.Fatal(err)
	}
	if both := Held(chain); both < 1.8*alone {
		t.Errorf("one takes %v, two %v", alone, both)
	}
}

// The size of a block is what it takes, of every kind.
func TestWeigh(t *testing.T) {
	for _, kind := range Kinds() {
		before := live()
		slots := []*Slot{NewSlot(1, kind, kind.New(), true, nil), NewSlot(2, kind, kind.New(), true, nil)}
		taken := (live() - before) / 2
		if said := slots[1].size; taken > said+said/10+40<<10 || said > taken+taken/10+40<<10 {
			t.Errorf("%s takes %d KB, %d said", kind.Name, taken>>10, said>>10)
		}
		runtime.KeepAlive(slots)
	}
}

// What long responses go through counts: twelve of 10 s play on the pedal,
// and sixteen, also of 3 s, are too much.
func TestStreamed(t *testing.T) {
	kind := Find("impulse-response-reverb")
	for _, test := range []struct {
		seconds float64
		count   int
		fits    bool
	}{{0.3, 16, true}, {3, 12, true}, {3, 16, false}, {10, 12, true}, {10, 16, false}, {30, 8, true}, {30, 12, false}} {
		file := interleave(roomResponse(48000, test.seconds, 1), roomResponse(48000, test.seconds, 2), 48000)
		chain := &Chain{}
		for i := range test.count {
			chain.Slots = append(chain.Slots, NewSlot(uint32(i+1), kind, load(t, kind.Name, file), true, nil))
		}
		if full := chain.Full(); full <= 1 != test.fits {
			t.Errorf("%d of %v s: %v", test.count, test.seconds, full)
		} else {
			t.Logf("%d of %v s: %.2f", test.count, test.seconds, full)
		}
	}
}

// A long response waits until its knobs stand still, and a short one does not.
func TestShapeWaits(t *testing.T) {
	kind := Find("impulse-response-reverb")
	for _, seconds := range []float64{0.5, 3} {
		block := load(t, kind.Name, encode(roomResponse(48000, seconds, 1), 48000, 3, 32, 1, false))
		inner, knobs := &block.(*widened).Stereo.(*impulseResponseReverb).responses, kind.Defaults()
		samples, output := make([]float32, Frames), make([]float32, Frames)
		run := func(size float32) *variant {
			knobs[2] = size
			block.(Stereo).ProcessStereo(samples, output, knobs, &Context{Tempo: 120})
			ready(block)
			return inner.last
		}
		first, made := run(100), 0
		for i := range Rate / Frames {
			if last := run(100 + float32(i%50)); last != first {
				first, made = last, made+1
			}
		}
		if (made == 0) != (seconds > 2) {
			t.Errorf("%v s: %d made while the knob turns", seconds, made)
		}
		for range Rate / Frames {
			run(70)
		}
		if inner.last == first || inner.shape[0] != 70 {
			t.Errorf("%v s: not made once it stands still", seconds)
		}
	}
}

// The memory of every kind counts, also of those that play two sides.
func TestHeldByEach(t *testing.T) {
	const budget = 1 << 30
	defer debug.SetMemoryLimit(debug.SetMemoryLimit(4 * budget))
	for _, kind := range Kinds() {
		slot := NewSlot(1, kind, kind.New(), true, nil)
		if said := int(Held(&Chain{Slots: []*Slot{slot}}) * budget); said < slot.size*99/100 || slot.size == 0 {
			t.Errorf("%s has %d bytes, %d said", kind.Name, slot.size, said)
		}
	}
}
