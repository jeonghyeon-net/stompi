//go:build tamago

package main

import (
	"bytes"
	"context"
	"sync"
	"sync/atomic"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/jeonghyeon-net/go-raspi5/board"
	"github.com/jeonghyeon-net/go-raspi5/disk"
	"github.com/jeonghyeon-net/go-raspi5/kv"
	"github.com/jeonghyeon-net/go-raspi5/wifi"
	"github.com/jeonghyeon-net/stompi/firmware/gen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

// pedal answers the calls in proto.
type pedal struct {
	card     *disk.FS
	db       *kv.DB
	radio    *wifi.Device
	dropouts atomic.Uint64
	pairing  atomic.Bool

	updating sync.Mutex
	upload   bytes.Buffer

	mu      sync.Mutex
	state   state
	changed chan struct{}
	log     []byte
}

func newPedal(version string) *pedal {
	return &pedal{state: state{
		sound:  &gen.SoundState{},
		wifi:   &gen.WifiState{},
		update: &gen.UpdateState{Version: version},
	}, changed: make(chan struct{})}
}

// state is what the phone watches, a part for each service.
type state struct {
	sound  *gen.SoundState
	wifi   *gen.WifiState
	update *gen.UpdateState
}

func (p *pedal) now() state {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.state
}

// change replaces the state, so that nobody sees half of a change.
func (p *pedal) change(f func(*state)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.state
	s.sound, s.wifi, s.update = proto.CloneOf(s.sound), proto.CloneOf(s.wifi), proto.CloneOf(s.update)
	f(&s)
	p.state = s
	close(p.changed)
	p.changed = make(chan struct{})
}

func (p *pedal) setBypass(on bool) { p.change(func(s *state) { s.sound.Bypass = on }) }

func (p *pedal) pair() {
	p.pairing.Store(true)
	time.AfterFunc(time.Minute, func() { p.pairing.Store(false) })
}

// Write keeps the end of the log.
func (p *pedal) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.log = append(p.log, b...)
	p.log = p.log[max(0, len(p.log)-16<<10):]
	return len(b), nil
}

// watch sends a part of the state now and after each change of it.
func watch[T proto.Message](ctx context.Context, p *pedal, part func(state) T, send func(T) error) error {
	var last T
	for {
		p.mu.Lock()
		now, changed := part(p.state), p.changed
		p.mu.Unlock()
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

// The services each watch their own part.
type (
	soundRPC  struct{ *pedal }
	wifiRPC   struct{ *pedal }
	updateRPC struct{ *pedal }
)

func (r soundRPC) Watch(ctx context.Context, _ *emptypb.Empty, s gen.SoundWatchServerStream) error {
	return watch(ctx, r.pedal, func(s state) *gen.SoundState { return s.sound }, s.Send)
}

func (r wifiRPC) Watch(ctx context.Context, _ *emptypb.Empty, s gen.WifiWatchServerStream) error {
	return watch(ctx, r.pedal, func(s state) *gen.WifiState { return s.wifi }, s.Send)
}

func (r updateRPC) Watch(ctx context.Context, _ *emptypb.Empty, s gen.UpdateWatchServerStream) error {
	return watch(ctx, r.pedal, func(s state) *gen.UpdateState { return s.update }, s.Send)
}

func (p *pedal) SetBypass(_ context.Context, r *gen.SetBypassRequest) (*emptypb.Empty, error) {
	p.setBypass(r.Bypass)
	return &emptypb.Empty{}, nil
}

func (p *pedal) Get(context.Context, *emptypb.Empty) (*gen.DebugReport, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return &gen.DebugReport{
		Log:         string(p.log),
		Temperature: float64(board.Temperature()) / 1000,
		Dropouts:    p.dropouts.Load(),
	}, nil
}

// answer passes the text of an error on to the phone.
func answer(err error) (*emptypb.Empty, error) {
	if err != nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, err.Error())
	}
	return &emptypb.Empty{}, nil
}
