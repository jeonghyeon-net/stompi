//go:build tamago

// Package sound sends the guitar through the Pisound and the effects to the
// amp.
package sound

import (
	"sync/atomic"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/i2s"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
	"github.com/jeonghyeon-net/stompi/firmware/internal/latency"
	"github.com/jeonghyeon-net/stompi/firmware/internal/service"
)

type Sound struct {
	state  *service.State[*proto.SoundState]
	engine *effect.Engine
	listen func([]float32)
	later  service.Later
	stream atomic.Pointer[i2s.Stream]
	meter  atomic.Pointer[latency.Meter] // that plays instead of the effects
}

// New plays through engine. listen hears the input, before the effects.
func New(engine *effect.Engine, listen func([]float32)) *Sound {
	return &Sound{state: service.NewState(&proto.SoundState{Settings: &proto.SoundSettings{}}), engine: engine, listen: listen}
}

// Dropouts counts the blocks that came or went too late.
func (s *Sound) Dropouts() uint64 {
	stream := s.stream.Load()
	if stream == nil {
		return 0
	}
	return stream.Overruns() + stream.Underruns()
}

// Load is the share of a block's time that the effects take.
func (s *Sound) Load() (mean, most float32) { return s.engine.Load() }

// Input is the loudest input since the last Load, from 0 to 1.
func (s *Sound) Input() float32 { return s.engine.Input() }

// Crew returns how many stages the audio loop had to do for its helpers, the
// longest that it waited for one, in blocks, and how many blocks were silent
// while the cores fetched a chain.
func (s *Sound) Crew() (alone uint64, held float32, fetches uint64) { return s.engine.Crew() }

// Silence is for how long the guitar has not been played, and nothing has rung on.
func (s *Sound) Silence() time.Duration { return s.engine.Silence() }

// Faults counts the blocks in which the effects made a number that is not one.
func (s *Sound) Faults() uint64 { return s.engine.Faults() }
