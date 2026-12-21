//go:build tamago

// Package sound sends the guitar through the Pisound and the effects to the
// amp.
package sound

import (
	"sync/atomic"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
	"github.com/jeonghyeon-net/stompi/firmware/internal/service"
)

type Sound struct {
	state    *service.State[*proto.SoundState]
	engine   *effect.Engine
	listen   func([]float32)
	dropouts atomic.Uint64
}

// New plays through engine. listen hears the input, before the effects.
func New(engine *effect.Engine, listen func([]float32)) *Sound {
	return &Sound{state: service.NewState(&proto.SoundState{}), engine: engine, listen: listen}
}
