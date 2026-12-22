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
