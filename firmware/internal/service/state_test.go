package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/wrapperspb"
)

// Who watches sees the state at once and after each change, but not a quiet one until the next,
// nor one that changes nothing. What was sent stays as it was.
func TestState(t *testing.T) {
	type number = wrapperspb.Int32Value
	state := NewState(&number{Value: 1})
	context, stop := context.WithCancel(t.Context())
	seen, done := make(chan *number), make(chan error)
	go func() {
		done <- state.Watch(context, func(now *number) error { seen <- now; return nil })
	}()
	to := func(value int32) func(*number) { return func(now *number) { now.Value = value } }
	first := <-seen
	if first.Value != 1 {
		t.Errorf("begins with %d", first.Value)
	}
	quiet := func(when string) {
		t.Helper()
		select {
		case now := <-seen:
			t.Errorf("%s it sends %d", when, now.Value)
		case <-time.After(20 * time.Millisecond):
		}
	}
	quiet("without a change")
	state.Change(to(1))
	quiet("after a change to the same")
	state.Quietly(to(2))
	quiet("after a quiet change")
	if now := state.Get(); now.Value != 2 || first.Value != 1 {
		t.Errorf("is %d, and what was sent %d", now.Value, first.Value)
	}
	state.Change(func(now *number) { now.Value++ })
	if now := <-seen; now.Value != 3 {
		t.Errorf("sends %d", now.Value)
	}
	stop()
	if err := <-done; err != nil {
		t.Error(err)
	}
	broken := errors.New("the phone is gone")
	if err := state.Watch(t.Context(), func(*number) error { return broken }); !errors.Is(err, broken) {
		t.Errorf("a phone that is gone: %v", err)
	}
}
