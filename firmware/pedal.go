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
	state   *gen.State
	changed chan struct{}
	log     []byte
}

func newPedal(version string) *pedal {
	return &pedal{state: &gen.State{
		Sound:  &gen.SoundState{},
		Wifi:   &gen.WifiState{},
		Update: &gen.UpdateState{Version: version},
	}, changed: make(chan struct{})}
}

func (p *pedal) now() *gen.State {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.state
}

// change replaces the state, so that nobody sees half of a change.
func (p *pedal) change(f func(*gen.State)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.state = proto.CloneOf(p.state)
	f(p.state)
	close(p.changed)
	p.changed = make(chan struct{})
}

func (p *pedal) setBypass(on bool) { p.change(func(s *gen.State) { s.Sound.Bypass = on }) }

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

func (p *pedal) Watch(ctx context.Context, _ *emptypb.Empty, s gen.PedalWatchServerStream) error {
	for {
		p.mu.Lock()
		state, changed := p.state, p.changed
		p.mu.Unlock()
		if err := s.Send(state); err != nil {
			return err
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return nil
		}
	}
}

func (p *pedal) SetBypass(_ context.Context, r *gen.SetBypassRequest) (*emptypb.Empty, error) {
	p.setBypass(r.Bypass)
	return &emptypb.Empty{}, nil
}

func (p *pedal) Debug(context.Context, *emptypb.Empty) (*gen.DebugResponse, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return &gen.DebugResponse{
		Log:         string(p.log),
		Temperature: float64(board.Temperature()) / 1000,
		Dropouts:    p.dropouts.Load(),
	}, nil
}

func (p *pedal) Restart(context.Context, *emptypb.Empty) (*emptypb.Empty, error) {
	time.AfterFunc(time.Second, board.Reboot)
	return &emptypb.Empty{}, nil
}

// answer passes the text of an error on to the phone.
func answer(err error) (*emptypb.Empty, error) {
	if err != nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, err.Error())
	}
	return &emptypb.Empty{}, nil
}
