package effect

import "testing"

// sides plays the left as it is and turns the right upside down.
type sides struct{}

func (sides) ProcessStereo(_, right []float32, _ []float32, _ *Context) {
	for i := range right {
		right[i] = -right[i]
	}
}

func TestStereo(t *testing.T) {
	kind := &Kind{Name: "sides"}
	before := NewSlot(1, gainKind, gain{}, true, []float32{2})
	maker := NewSlot(2, kind, wide(sides{}), true, nil)
	after := NewSlot(3, gainKind, gain{}, true, []float32{3})
	chain := &Chain{Slots: []*Slot{before, maker, after}}
	if twins := chain.Twins(); len(twins) != 1 || twins[0] != after {
		t.Fatalf("twins %v", twins)
	}
	after.Twin = gain{}
	left, right := make([]float32, Frames), make([]float32, Frames)
	for range 20 {
		for i := range left {
			left[i], right[i] = 0.1, 9
		}
		if !chain.Process(left, right, &Context{}) {
			t.Fatal("not stereo")
		}
	}
	if d := left[Frames-1] - 0.6; d > 1e-6 || d < -1e-6 || right[Frames-1] != -left[Frames-1] {
		t.Errorf("left %v, right %v", left[Frames-1], right[Frames-1])
	}
	chain.Slots = chain.Slots[:1]
	if chain.Process(left, right, &Context{}) {
		t.Error("stereo without a block that makes it")
	}
}

// Mono sends both sides to both outputs, which here cancel.
func TestEngineMono(t *testing.T) {
	engine := NewEngine()
	engine.Use(&Chain{Slots: []*Slot{NewSlot(1, &Kind{}, wide(sides{}), true, nil)}}, false)
	var phase float64
	last := func() []int32 {
		var frames []int32
		for range 200 {
			frames = block(Frames, &phase, 0.2)
			engine.Run(frames, func([]float32) {})
		}
		return frames
	}
	if frames := last(); frames[0] == 0 || frames[0] != -frames[1] {
		t.Errorf("stereo %d %d", frames[0], frames[1])
	}
	engine.SetMono(true)
	if frames := last(); frames[0] != 0 || frames[1] != 0 {
		t.Errorf("mono %d %d", frames[0], frames[1])
	}
}

// parting makes a sound stereo from a frame on, for a while.
type parting struct{ frame, from, to int }

func (p *parting) ProcessStereo(_, right []float32, _ []float32, _ *Context) {
	for i := range right {
		if p.frame++; p.frame > p.from && p.frame <= p.to {
			right[i] *= 0.5
		}
	}
}

// counted is an amp that knows how much it played.
type counted struct {
	*neuralAmpModeler
	frames int
}

func (c *counted) Process(samples, knobs []float32, context *Context) {
	c.frames += len(samples)
	c.neuralAmpModeler.Process(samples, knobs, context)
}

func (c *counted) wake(from Block) { c.neuralAmpModeler.wake(from.(*neuralAmpModeler)) }

// A twin rests while both sides are the same, and nobody hears it.
func TestTwinRests(t *testing.T) {
	kind, block := architecture2(t)
	_, right := architecture2(t)
	_, reference := architecture2(t)
	twin := &counted{neuralAmpModeler: right.(*neuralAmpModeler)}
	const from, to, all = 200 * Frames, 400 * Frames, 2*Rate + 400*Frames
	slot := NewSlot(2, kind, block, true, nil)
	slot.Twin = twin
	chain := &Chain{Slots: []*Slot{NewSlot(1, &Kind{}, wide(&parting{from: from, to: to}), true, nil), slot}}
	in, parted, context := guitar(float64(all)/Rate, 110), &parting{from: from, to: to}, &Context{Tempo: 120}
	for at := 0; at+Frames <= all; at += Frames {
		var left, right, want [Frames]float32
		copy(left[:], in[at:])
		copy(want[:], in[at:])
		chain.Process(left[:], right[:], context)
		parted.ProcessStereo(nil, want[:], nil, nil)
		reference.Process(want[:], kind.Defaults(), context)
		if at < 20*Frames { // in which the slots fade in
			continue
		}
		for i := range right {
			if d := right[i] - want[i]; d > 1e-4 || d < -1e-4 {
				t.Fatalf("frame %d is %v, not %v", at+i, right[i], want[i])
			}
		}
	}
	if twin.frames < to-from || twin.frames > to-from+Rate+Frames {
		t.Errorf("the twin played %d frames for %d in stereo", twin.frames, to-from)
	}
}
