// Package service holds what the services of the pedal share.
package service

import (
	"context"
	"sync"

	"google.golang.org/protobuf/proto"
)

// State is what the phone watches of a service. It is replaced, not changed,
// so that nobody sees half of a change.
type State[T proto.Message] struct {
	mu      sync.Mutex
	now     T
	changed chan struct{}
}

func NewState[T proto.Message](now T) *State[T] {
	return &State[T]{now: now, changed: make(chan struct{})}
}

func (s *State[T]) Get() T {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.now
}

func (s *State[T]) Change(change func(T)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := proto.CloneOf(s.now)
	change(next)
	s.now = next
	close(s.changed)
	s.changed = make(chan struct{})
}

// Quietly changes the state without telling the watchers: they see it with
// the next change. It suits what changes often, such as a knob turning.
func (s *State[T]) Quietly(change func(T)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := proto.CloneOf(s.now)
	change(next)
	s.now = next
}

// Watch sends the state now and after each change.
func (s *State[T]) Watch(context context.Context, send func(T) error) error {
	var last T
	for {
		s.mu.Lock()
		now, changed := s.now, s.changed
		s.mu.Unlock()
		if !proto.Equal(now, last) {
			if err := send(now); err != nil {
				return err
			}
			last = now
		}
		select {
		case <-changed:
		case <-context.Done():
			return nil
		}
	}
}
