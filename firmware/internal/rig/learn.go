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
	// attention is after how many of them the pedal stops listening. The phone of an app that
	// learns may be in a pocket, and meanwhile the switches do nothing.
	attention = 120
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
	end := time.NewTimer(attention * silence)
	defer end.Stop()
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
		case <-end.C:
			return nil
		case heard := <-mine.heard:
			end.Reset(attention * silence)
			if lesson.hear(heard) {
				over.Reset(silence)
			}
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

// spoken is what came with one number since the lesson began.
type spoken struct {
	first          trigger   // of the last press
	began          time.Time // that press
	press          []uint32  // the values since the last silence
	at             time.Time // of the last message that counts
	any            time.Time // and of any
	rest           uint32    // the last value that counts
	low, top, last uint32
	between        map[uint32]bool
	moved          bool // further than a pedal that trembles
	alone          int  // messages since the number that is learned spoke
}

func (s *spoken) control() bool { return s.first.sort == proto.Trigger_CONTROL_CHANGE }

// trembles reports whether these are only the small movements of a pedal at rest.
func (s *spoken) trembles() bool { return s.control() && !s.moved && s.low != s.top }

func (s *spoken) pedal() bool { return s.control() && s.moved && len(s.between) > 2 }

// hear notes a message, and reports whether it counts: it does not if it is only a few
// steps away from the one before.
func (s *spoken) hear(next heard, mine bool) bool {
	value, few := next.trigger.value, uint32(8)
	if value == 0 || s.rest == 0 {
		few = 4
	}
	far := max(value, s.rest)-min(value, s.rest) >= few
	fresh := s.any.IsZero()
	if fresh {
		s.low, s.top, s.between, far = value, value, map[uint32]bool{}, false
	}
	counts := fresh || far || next.trigger.sort != proto.Trigger_CONTROL_CHANGE || s.low == s.top && s.low == value
	s.any, s.last, s.low, s.top, s.moved = next.at, value, min(s.low, value), max(s.top, value), s.moved || far
	if value > 0 && value < 127 {
		s.between[value] = true
	}
	if !counts {
		return false
	}
	if len(s.press) == 0 || !mine && next.at.Sub(s.at) >= silence {
		s.press, s.began, s.first = nil, next.at, next.trigger
	}
	if len(s.press) < 8 {
		s.press = append(s.press, value)
	}
	s.at, s.rest = next.at, value
	return true
}

// lesson finds out what a switch or a pedal sends, from two presses or a movement. The
// controller may have another pedal, which is never quite at rest.
type lesson struct {
	step    proto.Learning_Step
	control *proto.Control
	last    heard
	news    bool // the app does not know of the last one yet
	numbers []*spoken
	mine    *spoken  // the one that is learned
	before  []uint32 // how the presses before began
}

func (t trigger) like(other trigger) bool {
	return t.sort == other.sort && t.channel == other.channel && t.number == other.number
}

func (l *lesson) find(like trigger) *spoken {
	for _, one := range l.numbers {
		if one.first.like(like) {
			return one
		}
	}
	return nil
}

// hear reports whether the message belongs to what is learned, which then goes on.
func (l *lesson) hear(next heard) bool {
	one := l.find(next.trigger)
	if one == nil {
		one = &spoken{first: next.trigger}
		l.numbers = append(l.numbers, one)
	}
	counts := one.hear(next, one == l.mine)
	if l.isFine(next) {
		return false
	}
	switch {
	case one == l.mine:
		if one.trembles() && l.step == proto.Learning_AGAIN {
			l.drop()
			return false
		}
	case !counts:
		return false
	case l.mine == nil:
		l.begin(one)
	default:
		if one.alone++; l.isWith(one) || !l.givesWayTo(one) {
			return false
		}
		l.begin(one)
	}
	if !counts {
		return false
	}
	for _, other := range l.numbers {
		other.alone = 0
	}
	l.last, l.news = next, true
	return true
}

// isFine reports whether a message only tells the position of a pedal more finely, as
// the control changes from 32 to 63 do right after those from 0 to 31.
func (l *lesson) isFine(next heard) bool {
	fine := next.trigger
	if fine.sort != proto.Trigger_CONTROL_CHANGE || fine.number < 32 || fine.number > 63 {
		return false
	}
	coarse := fine
	coarse.number -= 32
	main := l.find(coarse)
	if main == nil || next.at.Sub(main.any) >= together {
		return false
	}
	if main == l.mine {
		l.add(fine)
	}
	return true
}

// begin learns a number, with those that the same press sent.
func (l *lesson) begin(one *spoken) {
	l.step, l.mine, l.before = proto.Learning_PRESS, one, nil
	l.control = &proto.Control{Triggers: []*proto.Trigger{one.first.proto()}}
	for _, other := range l.numbers {
		l.isWith(other)
	}
}

func (l *lesson) drop() {
	l.step, l.mine, l.control, l.before = proto.Learning_PRESS, nil, nil, nil
	l.last, l.news = heard{}, true
}

// isWith reports whether a number comes with the one that is learned: a controller may
// send several messages at a press.
func (l *lesson) isWith(other *spoken) bool {
	if slices.ContainsFunc(l.control.Triggers, func(known *proto.Trigger) bool { return triggerFrom(known).like(other.first) }) {
		return true
	}
	if after := other.began.Sub(l.mine.began); after < 0 || after >= together {
		return false
	}
	return l.add(other.first)
}

func (l *lesson) add(trigger trigger) bool {
	known := slices.ContainsFunc(l.control.Triggers, func(known *proto.Trigger) bool { return triggerFrom(known).like(trigger) })
	if !known && len(l.control.Triggers) < 8 {
		l.control.Triggers = append(l.control.Triggers, trigger.proto())
	}
	return true
}

func triggerFrom(known *proto.Trigger) trigger {
	return trigger{sort: known.Sort, channel: known.Channel, number: known.Number, value: known.Value}
}

// givesWayTo reports whether another number is what the player means: a clear press, when
// what is learned until now may only be a pedal at rest, or one that was touched before.
func (l *lesson) givesWayTo(other *spoken) bool {
	mine := l.mine
	inside := func(value uint32) bool { return value > 0 && value < 127 }
	if mine.trembles() {
		return true
	}
	if mine.control() && !mine.moved && inside(mine.rest) && (!other.control() || other.moved || !inside(other.rest)) {
		return true
	}
	if mine.pedal() {
		return !other.control() || other.alone >= 2
	}
	return other.alone >= 2 && other.began.Sub(mine.at) >= silence
}

// settle draws the conclusion once nothing comes any more. It reports whether there is
// one.
func (l *lesson) settle() bool {
	if l.mine == nil || len(l.mine.press) == 0 {
		return false
	}
	if l.mine.trembles() {
		l.drop()
		return true
	}
	mine, press, first := l.mine, l.mine.press, l.control.Triggers[0]
	mine.press = nil
	switch other := slices.IndexFunc(press, func(value uint32) bool { return value != press[0] }); {
	case l.step == proto.Learning_HEEL_TO_TOE:
		if mine.top-mine.low < 16 {
			return false
		}
		// where it ends is the toe, also of a pedal that is wired the other way round
		if l.control.Released, l.control.Pressed = mine.low, mine.top; mine.last-mine.low < mine.top-mine.last {
			l.control.Released, l.control.Pressed = mine.top, mine.low
		}
		l.step, l.control.Press = proto.Learning_DONE, proto.Control_MOVES
	case mine.pedal():
		l.step = proto.Learning_HEEL_TO_TOE
	case other >= 0 && (first.Sort != proto.Trigger_NOTE || slices.Contains(press, 0)):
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
