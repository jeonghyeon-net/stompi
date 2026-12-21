//go:build tamago

package sound

import (
	"context"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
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
