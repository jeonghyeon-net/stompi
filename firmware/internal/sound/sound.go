//go:build tamago

// Package sound sends the guitar through the Pisound to the amp.
package sound

import (
	"sync/atomic"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/service"
)

type Sound struct {
	state    *service.State[*proto.SoundState]
	dropouts atomic.Uint64
}

func New() *Sound { return &Sound{state: service.NewState(&proto.SoundState{})} }
