package rig

import (
	"context"
	"slices"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

const (
	// silence is how long nothing comes until a press or a movement is over.
	silence = time.Second
	// together is how far apart the messages of one press are.
	together = 30 * time.Millisecond
	// shown is how often the app hears of a message.
	shown = 100 * time.Millisecond
)

// learner hears the messages instead of the rig.
type learner struct{ heard chan heard }

type heard struct {
	source  string
	trigger trigger
	at      time.Time
}

func (l *learner) hear(source string, trigger trigger, at time.Time) {
	select {
	case l.heard <- heard{source, trigger, at}:
	default: // there is enough to learn from
	}
}

func (r *Rig) Learn(context context.Context, _ *emptypb.Empty, stream proto.ControllersLearnServerStream) error {
	return r.learn(context, stream.Send, silence)
}

func (r *Rig) learn(context context.Context, send func(*proto.Learning) error, silence time.Duration) error {
	mine := &learner{heard: make(chan heard, 256)}
	r.learner.Store(mine)
	defer r.learner.CompareAndSwap(mine, nil) // unless another phone learns now
	lesson, changed := &lesson{}, true
	told := time.NewTicker(shown)
	defer told.Stop()
	over := time.NewTimer(silence)
	defer over.Stop()
	for {
		if changed {
			if err := send(r.progress(lesson)); err != nil || lesson.step == proto.Learning_DONE {
				return err
			}
			changed = false
		}
		select {
		case <-context.Done():
			return nil
		case heard := <-mine.heard:
			lesson.hear(heard)
			over.Reset(silence)
		case <-told.C:
			changed, lesson.news = lesson.news, false
		case <-over.C:
			changed = lesson.settle() || lesson.news
			lesson.news = false
		}
	}
}

func (r *Rig) progress(lesson *lesson) *proto.Learning {
	r.mu.Lock()
	defer r.mu.Unlock()
	learning := &proto.Learning{Step: lesson.step}
	if last := lesson.last; last.source != "" {
		learning.Last = last.trigger.proto()
		learning.Controller = last.source
		for _, controller := range r.controllers {
			if controller.Id == last.source {
				learning.Controller = controller.Name
			}
		}
	}
	if lesson.step == proto.Learning_DONE {
		learning.Control = lesson.control
		learning.Known = slices.ContainsFunc(r.controls.Controls, func(known *proto.Control) bool { return alike(known, lesson.control) })
	}
	return learning
}

func (t trigger) proto() *proto.Trigger {
	return &proto.Trigger{Sort: t.sort, Channel: t.channel, Number: t.number, Value: t.value}
}

// lesson finds out what a switch or a pedal sends, from two presses or a movement.
type lesson struct {
	step     proto.Learning_Step
	control  *proto.Control
	last     heard
	news     bool // the app does not know of the last one yet
	started  time.Time
	press    []uint32 // the values since the last silence
	before   []uint32 // the press before
	between  map[uint32]bool
	low, top uint32
	now      uint32
}

func (l *lesson) hear(next heard) {
	l.last, l.news = next, true
	trigger := next.trigger.proto()
	same := func(known *proto.Trigger) bool {
		return known.Sort == trigger.Sort && known.Channel == trigger.Channel && known.Number == trigger.Number
	}
	if l.control == nil {
		l.control = &proto.Control{Triggers: []*proto.Trigger{trigger}}
		l.started, l.low, l.top, l.between = next.at, 127, 0, map[uint32]bool{}
	} else if !same(l.control.Triggers[0]) {
		if next.at.Sub(l.started) < together && !slices.ContainsFunc(l.control.Triggers, same) && len(l.control.Triggers) < 8 {
			l.control.Triggers = append(l.control.Triggers, trigger)
		}
		return
	}
	if len(l.press) < 8 {
		l.press = append(l.press, trigger.Value)
	}
	if trigger.Value > 0 && trigger.Value < 127 {
		l.between[trigger.Value] = true
	}
	l.now, l.low, l.top = trigger.Value, min(l.low, trigger.Value), max(l.top, trigger.Value)
}

// settle draws the conclusion once nothing comes any more. It reports whether there is
// one.
func (l *lesson) settle() bool {
	if len(l.press) == 0 {
		return false
	}
	press, first := l.press, l.control.Triggers[0]
	l.press = nil
	switch other := slices.IndexFunc(press, func(value uint32) bool { return value != press[0] }); {
	case l.step == proto.Learning_HEEL_TO_TOE:
		if l.top-l.low < 16 {
			return false
		}
		// where it ends is the toe, also of a pedal that is wired the other way round
		if l.control.Released, l.control.Pressed = l.low, l.top; l.now-l.low < l.top-l.now {
			l.control.Released, l.control.Pressed = l.top, l.low
		}
		l.step, l.control.Press = proto.Learning_DONE, proto.Control_MOVES
	case len(l.between) > 2 && first.Sort == proto.Trigger_CONTROL_CHANGE:
		l.step = proto.Learning_HEEL_TO_TOE
	case other >= 0:
		released := press[other]
		if released == first.Value {
			released = press[0] // of the press before
		}
		l.done(proto.Control_HOLDS, released)
	case first.Sort == proto.Trigger_PROGRAM_CHANGE:
		l.done(proto.Control_REPEATS, 0)
	case first.Sort == proto.Trigger_NOTE:
		l.done(proto.Control_TURNS, 0) // it is never as loud twice
	case len(l.before) == 0 || press[0] != l.before[0] && len(l.before) == 1:
		// the foot may have stayed longer than the silence, so another value asks again
		l.before = append(l.before, press[0])
		l.step = proto.Learning_AGAIN
	case slices.ContainsFunc(l.before, func(value uint32) bool { return value != press[0] }):
		l.done(proto.Control_TURNS, 0)
	default:
		l.done(proto.Control_REPEATS, 0)
	}
	return true
}

func (l *lesson) done(press proto.Control_Press, released uint32) {
	l.step, l.control.Press, l.control.Released = proto.Learning_DONE, press, released
	l.control.Pressed = l.control.Triggers[0].Value
}
