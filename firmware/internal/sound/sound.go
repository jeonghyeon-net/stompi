//go:build tamago

// Package sound sends the guitar through the Pisound to the amp.
package sound

import (
	"context"
	"sync/atomic"

	"github.com/jeonghyeon-net/go-raspi5/gpio"
	"github.com/jeonghyeon-net/go-raspi5/i2s"
	"github.com/jeonghyeon-net/stompi/firmware/internal/gen"
	"github.com/jeonghyeon-net/stompi/firmware/internal/state"
	"google.golang.org/protobuf/types/known/emptypb"
)

type Sound struct {
	state    *state.State[*gen.SoundState]
	dropouts atomic.Uint64
}

func New() *Sound { return &Sound{state: state.New(&gen.SoundState{})} }

func (s *Sound) Play() error {
	// The converter reads its sample rate, 48 kHz, when it leaves the reset.
	const reset, osr0, osr1, osr2 = 12, 13, 26, 16
	for _, pin := range []struct {
		number int
		high   bool
	}{{reset, false}, {osr0, true}, {osr1, false}, {osr2, false}, {reset, true}} {
		g, err := gpio.Open(pin.number)
		if err != nil {
			return err
		}
		g.Set(pin.high)
		g.Output()
	}
	in, err := i2s.Open(i2s.Config{Slave: true})
	if err != nil {
		return err
	}
	block := make([]int32, 2*64)
	for {
		if err := in.Read(block); err != nil {
			return err
		}
		for i := 0; i < len(block); i += 2 {
			block[i+1] = block[i] // a guitar cable has the left channel only
		}
		if err := in.Write(block); err != nil {
			return err
		}
		s.dropouts.Store(in.Overruns() + in.Underruns())
	}
}

func (s *Sound) Dropouts() uint64 { return s.dropouts.Load() }

func (s *Sound) Bypassed() bool { return s.state.Get().Bypass }

func (s *Sound) Switch() {
	s.state.Change(func(n *gen.SoundState) { n.Bypass = !n.Bypass })
}

func (s *Sound) Watch(ctx context.Context, _ *emptypb.Empty, stream gen.SoundWatchServerStream) error {
	return s.state.Watch(ctx, stream.Send)
}

func (s *Sound) SetBypass(_ context.Context, r *gen.SetBypassRequest) (*emptypb.Empty, error) {
	s.state.Change(func(n *gen.SoundState) { n.Bypass = r.Bypass })
	return &emptypb.Empty{}, nil
}
