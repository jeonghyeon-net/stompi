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

func (s *Sound) Switch() { s.Bypass(!s.Bypassed()) }

// Follow calls changed now and whenever the bypass or a level changes.
func (s *Sound) Follow(changed func()) error {
	return s.state.Watch(context.Background(), func(*proto.SoundState) error {
		changed()
		return nil
	})
}

func (s *Sound) Bypass(on bool) {
	s.engine.Bypass(on)
	s.state.Change(func(state *proto.SoundState) { state.Bypass = on })
}

func (s *Sound) Watch(context context.Context, _ *emptypb.Empty, stream proto.SoundWatchServerStream) error {
	return s.state.Watch(context, stream.Send)
}

func (s *Sound) SetBypass(_ context.Context, request *proto.SetBypassRequest) (*emptypb.Empty, error) {
	s.Bypass(request.Bypass)
	return &emptypb.Empty{}, nil
}

// Start sets the levels and the output as they were set last.
func (s *Sound) Start(database *kv.DB) {
	s.later.Database = database
	settings := &proto.SoundSettings{}
	if data, err := database.Get("sound"); err == nil && protobuf.Unmarshal(data, settings) == nil {
		s.set(settings)
	}
}

func (s *Sound) set(settings *proto.SoundSettings) {
	s.engine.SetGains(settings.Input, settings.Output)
	s.engine.SetMono(settings.Mono)
	s.state.Change(func(state *proto.SoundState) { state.Settings = settings })
}

func (s *Sound) Set(_ context.Context, settings *proto.SoundSettings) (*emptypb.Empty, error) {
	if s.later.Database == nil || !(max(settings.Input, -settings.Input, settings.Output, -settings.Output) <= 24) {
		return service.Answer(errors.New("the levels are from -24 to 24 dB"))
	}
	s.set(settings)
	data, err := protobuf.Marshal(settings)
	if err == nil {
		s.later.Put("sound", data)
	}
	return service.Answer(err)
}
