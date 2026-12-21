//go:build tamago

// Package state holds what the phone watches of a service.
package state

import (
	"context"
	"sync"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

// State is replaced, not changed, so that nobody sees half of a change.
type State[T proto.Message] struct {
	mu      sync.Mutex
	now     T
	changed chan struct{}
}

func New[T proto.Message](now T) *State[T] {
	return &State[T]{now: now, changed: make(chan struct{})}
}

func (s *State[T]) Get() T {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.now
}

func (s *State[T]) Change(f func(T)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := proto.CloneOf(s.now)
	f(next)
	s.now = next
	close(s.changed)
	s.changed = make(chan struct{})
}

// Watch sends the state now and after each change.
func (s *State[T]) Watch(ctx context.Context, send func(T) error) error {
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
		case <-ctx.Done():
			return nil
		}
	}
}

// Answer passes the text of an error on to the phone.
func Answer(err error) (*emptypb.Empty, error) {
	if err != nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, err.Error())
	}
	return &emptypb.Empty{}, nil
}
