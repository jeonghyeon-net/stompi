package effect

import (
	"math"
	"testing"
	"time"
)

// stage is an engine with a clock that goes with the sound.
type stage struct {
	*Engine
	now  time.Time
	in   []float32
	out  [2][]float32
	size int
}

func newStage(in []float32) *stage {
	stage := &stage{Engine: NewEngine(), now: time.Now(), in: in, size: Frames}
	stage.Clock = func() time.Time { return stage.now }
	return stage
}

func (s *stage) at(frame int) time.Time {
	return s.now.Add(time.Duration(frame-len(s.out[0])) * time.Second / Rate)
}

func (s *stage) to(frame int) {
	block := make([]int32, 2*s.size)
	for len(s.out[0]) < frame {
		for i := range s.size {
			block[2*i] = int32(s.in[len(s.out[0])+i] * (1 << 31))
		}
		s.Run(block, func([]float32) {})
		for i := range s.size {
			s.out[0] = append(s.out[0], float32(block[2*i])/(1<<31))
			s.out[1] = append(s.out[1], float32(block[2*i+1])/(1<<31))
		}
		s.now = s.now.Add(time.Duration(s.size) * time.Second / Rate)
	}
}

func looperIn(engine *Engine) *Slot { return NewSlot(9, Find("looper"), engine.Looper, true, nil) }

// Behind the chain nothing touches the loop: no preset, no block and no bypass. In the chain
// it goes on in time, through chains without it too.
func TestLooperPlaysOverPresets(t *testing.T) {
	const start, length = Rate, Rate
	in := plucks(16*Rate, start)
	for name, inside := range map[string]bool{"behind": false, "in the chain": true} {
		s := newStage(in)
		chain := func(loop bool) *Chain {
			all := []*Slot{NewSlot(1, gainKind, gain{}, true, []float32{1})}
			if loop && inside {
				all = append(all, looperIn(s.Engine))
			}
			return &Chain{Slots: all}
		}
		s.Use(chain(true), true)
		s.to(start)
		s.Press(PressSwitch, s.at(start))
		s.to(start + length)
		s.Press(PressSwitch, s.at(start+length))
		for i, change := range []func(){
			func() { s.Use(chain(true), true) },
			func() { s.Use(chain(false), true) },
			func() { s.Use(chain(true), true) },
			func() { s.SetTempo(77); s.Use(&Chain{}, true) },
			func() { s.Bypass(true) },
			func() { s.Bypass(false); s.Use(chain(true), true) },
		} {
			s.to(start + (i+2)*length + 40*Frames)
			change()
		}
		s.to(start + 12*length)
		for round := 2; round < 11; round++ {
			if inside && round < 9 {
				continue // it dips with the rest
			}
			for i := range length - fade {
				if d := s.out[0][start+round*length+i] - in[start+i]; d > 2e-6 || d < -2e-6 {
					t.Fatalf("%s: round %d is %v off at frame %d", name, round, d, i)
				}
			}
		}
	}
}

// The click goes to the player and never to the tape, wherever the looper is, and what is
// played on the one is the start of the loop.
func TestLooperClickIsNotOnTheTape(t *testing.T) {
	const beat, press = Rate / 2, 9600
	one := press + 4*beat
	in := plucks(one+18*beat, one+roundTrip)
	for name, inside := range map[string]bool{"behind": false, "in the chain": true} {
		s := newStage(in)
		slots := []*Slot{NewSlot(1, gainKind, gain{}, true, []float32{1})}
		if inside {
			slots = append([]*Slot{looperIn(s.Engine)}, slots...)
		}
		s.Use(&Chain{Slots: slots}, false)
		s.Looper.Configure(LooperSettings{Start: StartCounted, Count: 4, Bars: 1, Click: ClickAlways})
		s.to(press)
		s.Press(PressSwitch, s.at(press))
		s.to(one + 8*beat)
		for i := range 11 {
			if at := press + i*beat; peak(s.out[0][at:at+50]) < 0.1 {
				t.Errorf("%s: no click at beat %d", name, i)
			}
		}
		s.Looper.Configure(LooperSettings{})
		s.to(one + 16*beat)
		for i := range 4*beat - fade {
			if d := s.out[1][one+12*beat+i] - in[one+roundTrip+i]; d > 2e-6 || d < -2e-6 {
				t.Fatalf("%s: the loop is %v off at frame %d", name, d, i)
			}
		}
	}
}

// A press is where the foot was, by the time that it has.
func TestLooperGoesByTheTimeOfThePress(t *testing.T) {
	in := plucks(6*Rate, 50001, 50001+70003)
	s := newStage(in)
	s.to(50001 + 2000)
	s.Press(PressSwitch, s.at(50001))
	s.to(50001 + 70003 + 3000)
	s.Press(PressSwitch, s.at(50001+70003))
	s.to(5 * Rate)
	if length := s.Looper.State().Length; length < 70002 || length > 70004 {
		t.Errorf("the loop has %d frames, want 70003", length)
	}
}

// The looper takes little time, no memory, and no lock that waits.
func TestLooperAllocatesNothing(t *testing.T) {
	s := newStage(make([]float32, 100*Rate))
	block := make([]int32, 2*Frames)
	s.Looper.Configure(LooperSettings{Start: StartPlayed, Click: ClickAlways, Overdubs: true, Bars: 1})
	step := 0
	if count := testing.AllocsPerRun(3000, func() {
		if step++; step%100 == 0 {
			s.Looper.Press([]LooperPress{PressSwitch, PressRecordSwitch, PressUndo, PressRedo, PressClear, PressUndo, PressOnce}[step/100%7], s.frame)
		}
		s.Run(block, func([]float32) {})
	}); count != 0 {
		t.Errorf("%v allocations for a block", count)
	}
	s.Looper.mutex.Lock() // somebody reads the state
	s.Run(block, func([]float32) {})
	s.Looper.mutex.Unlock()
}

func BenchmarkLooper(b *testing.B) {
	looper, knobs, context := NewLooper(), Find("looper").Defaults(), Context{Tempo: 120}
	var left, right [Frames]float32
	run := func(count int) {
		for range count {
			looper.ProcessStereo(left[:], right[:], knobs, &context)
		}
	}
	run(1)
	b.Run("empty", func(b *testing.B) { run(b.N) })
	looper.Press(PressRecord, 0)
	run(30 * Rate / Frames)
	looper.Press(PressPlay, math.MaxInt)
	run(1)
	b.Run("plays", func(b *testing.B) { run(b.N) })
	looper.Press(PressOverdub, math.MaxInt)
	run(10000)
	b.Run("overdubs", func(b *testing.B) { run(b.N) })
	knobs[3] = 1
	run(10000)
	b.Run("overdubs at half speed", func(b *testing.B) { run(b.N) })
}
