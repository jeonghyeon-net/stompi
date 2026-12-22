//go:build tamago

package sound

import (
	"context"
	"errors"

	"github.com/jeonghyeon-net/go-raspi5/kv"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/service"
	protobuf "google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

func (s *Sound) Bypassed() bool { return s.state.Get().Bypass }

func (s *Sound) Switch() { s.bypass(!s.Bypassed()) }

func (s *Sound) bypass(on bool) {
	s.engine.Bypass(on)
	s.state.Change(func(n *proto.SoundState) { n.Bypass = on })
}

func (s *Sound) Watch(ctx context.Context, _ *emptypb.Empty, stream proto.SoundWatchServerStream) error {
	return s.state.Watch(ctx, stream.Send)
}

func (s *Sound) SetBypass(_ context.Context, r *proto.SetBypassRequest) (*emptypb.Empty, error) {
	s.bypass(r.Bypass)
	return &emptypb.Empty{}, nil
}

// Start sets the levels and the output as they were set last.
func (s *Sound) Start(db *kv.DB) {
	s.later.Database = db
	n := &proto.SoundSettings{}
	if b, err := db.Get("sound"); err == nil && protobuf.Unmarshal(b, n) == nil {
		s.set(n)
	}
}

func (s *Sound) set(n *proto.SoundSettings) {
	s.engine.SetGains(n.Input, n.Output)
	s.engine.SetMono(n.Mono)
	s.state.Change(func(state *proto.SoundState) { state.Settings = n })
}

func (s *Sound) Set(_ context.Context, r *proto.SoundSettings) (*emptypb.Empty, error) {
	if s.later.Database == nil || !(max(r.Input, -r.Input, r.Output, -r.Output) <= 24) {
		return service.Answer(errors.New("the levels are from -24 to 24 dB"))
	}
	s.set(r)
	b, err := protobuf.Marshal(r)
	if err == nil {
		s.later.Put("sound", b)
	}
	return service.Answer(err)
}
