package effect

import "testing"

// sides plays the left as it is and turns the right upside down.
type sides struct{}

func (sides) ProcessStereo(_, r []float32, _ []float32, _ *Context) {
	for i := range r {
		r[i] = -r[i]
	}
}

func TestStereo(t *testing.T) {
	k := &Kind{Name: "sides"}
	before := NewSlot(1, gainKind, gain{}, true, []float32{2})
	maker := NewSlot(2, k, wide(sides{}), true, nil)
	after := NewSlot(3, gainKind, gain{}, true, []float32{3})
	c := &Chain{Slots: []*Slot{before, maker, after}}
	if twins := c.Twins(); len(twins) != 1 || twins[0] != after {
		t.Fatalf("twins %v", twins)
	}
	after.Twin = gain{}
	l, r := make([]float32, Frames), make([]float32, Frames)
	for range 20 {
		for i := range l {
			l[i], r[i] = 0.1, 9
		}
		if !c.Process(l, r, &Context{}) {
			t.Fatal("not stereo")
		}
	}
	if d := l[Frames-1] - 0.6; d > 1e-6 || d < -1e-6 || r[Frames-1] != -l[Frames-1] {
		t.Errorf("left %v, right %v", l[Frames-1], r[Frames-1])
	}
	c.Slots = c.Slots[:1]
	if c.Process(l, r, &Context{}) {
		t.Error("stereo without a block that makes it")
	}
}

// Mono sends both sides to both outputs, which here cancel.
func TestEngineMono(t *testing.T) {
	e := NewEngine()
	e.Use(&Chain{Slots: []*Slot{NewSlot(1, &Kind{}, wide(sides{}), true, nil)}}, false)
	var phase float64
	last := func() []int32 {
		var b []int32
		for range 20 {
			b = block(Frames, &phase, 0.2)
			e.Run(b, func([]float32) {})
		}
		return b
	}
	if b := last(); b[0] == 0 || b[0] != -b[1] {
		t.Errorf("stereo %d %d", b[0], b[1])
	}
	e.SetMono(true)
	if b := last(); b[0] != 0 || b[1] != 0 {
		t.Errorf("mono %d %d", b[0], b[1])
	}
}

// parting makes a sound stereo from a frame on, for a while.
type parting struct{ frame, from, to int }

func (p *parting) ProcessStereo(_, r []float32, _ []float32, _ *Context) {
	for i := range r {
		if p.frame++; p.frame > p.from && p.frame <= p.to {
			r[i] *= 0.5
		}
	}
}

// counted is an amp that knows how much it played.
type counted struct {
	*amp
	frames int
}

func (c *counted) Process(x, p []float32, ctx *Context) {
	c.frames += len(x)
	c.amp.Process(x, p, ctx)
}

func (c *counted) wake(from Block) { c.amp.wake(from.(*amp)) }

// A twin rests while both sides are the same, and nobody hears it.
func TestTwinRests(t *testing.T) {
	k, block := a2(t)
	_, right := a2(t)
	_, reference := a2(t)
	twin := &counted{amp: right.(*amp)}
	const from, to, all = 200 * Frames, 400 * Frames, 2*Rate + 400*Frames
	slot := NewSlot(2, k, block, true, nil)
	slot.Twin = twin
	c := &Chain{Slots: []*Slot{NewSlot(1, &Kind{}, wide(&parting{from: from, to: to}), true, nil), slot}}
	in, parted, ctx := guitar(float64(all)/Rate, 110), &parting{from: from, to: to}, &Context{Tempo: 120}
	for at := 0; at+Frames <= all; at += Frames {
		var l, r, want [Frames]float32
		copy(l[:], in[at:])
		copy(want[:], in[at:])
		c.Process(l[:], r[:], ctx)
		parted.ProcessStereo(nil, want[:], nil, nil)
		reference.Process(want[:], k.Defaults(), ctx)
		if at < 20*Frames { // in which the slots fade in
			continue
		}
		for i := range r {
			if d := r[i] - want[i]; d > 1e-4 || d < -1e-4 {
				t.Fatalf("frame %d is %v, not %v", at+i, r[i], want[i])
			}
		}
	}
	if twin.frames < to-from || twin.frames > to-from+Rate+Frames {
		t.Errorf("the twin played %d frames for %d in stereo", twin.frames, to-from)
	}
}
