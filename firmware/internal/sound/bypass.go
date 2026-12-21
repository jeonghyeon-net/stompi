//go:build tamago

package sound

import (
	"context"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/midi"
	"google.golang.org/protobuf/types/known/emptypb"
)

func (s *Sound) Bypassed() bool { return s.state.Get().Bypass }

func (s *Sound) Switch() {
	s.state.Change(func(n *proto.SoundState) { n.Bypass = !n.Bypass })
}

func (s *Sound) Watch(ctx context.Context, _ *emptypb.Empty, stream proto.SoundWatchServerStream) error {
	return s.state.Watch(ctx, stream.Send)
}

func (s *Sound) SetBypass(_ context.Context, r *proto.SetBypassRequest) (*emptypb.Empty, error) {
	s.state.Change(func(n *proto.SoundState) { n.Bypass = r.Bypass })
	return &emptypb.Empty{}, nil
}

// Receive switches the bypass when a footswitch of a MIDI controller goes down.
func (s *Sound) Receive(m midi.Message) {
	if m.Pressed() {
		s.Switch()
	}
}
