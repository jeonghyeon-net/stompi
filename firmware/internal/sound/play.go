//go:build tamago

package sound

import (
	"log"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
	"github.com/jeonghyeon-net/stompi/firmware/internal/pisound"
)

// frames is the size of a block. The sound comes out two blocks after it went
// in, so 32 make 1.3 ms. The converters take no less.
const frames = effect.Frames

// Play runs the sound, block by block.
func (s *Sound) Play() error {
	stream, err := pisound.OpenAudio(48000, frames)
	if err != nil {
		return err
	}
	block := make([]int32, 2*frames)
	// the converters set the rate, so it is measured once to be sure of it
	start, counted := time.Now(), 0
	for {
		if err := stream.Read(block); err != nil {
			return err
		}
		s.engine.Run(block, s.listen)
		if err := stream.Write(block); err != nil {
			return err
		}
		s.dropouts.Store(stream.Overruns() + stream.Underruns())
		if counted += frames; counted == 5*48000 {
			log.Printf("audio: %.0f frames a second", float64(counted)/time.Since(start).Seconds())
		}
	}
}

// Dropouts counts the blocks that came or went too late.
func (s *Sound) Dropouts() uint64 { return s.dropouts.Load() }

// Load is the share of a block's time that the effects take.
func (s *Sound) Load() (mean, most float32) { return s.engine.Load() }

// Input is the loudest input since the last Load, from 0 to 1.
func (s *Sound) Input() float32 { return s.engine.Input() }

// Faults counts the blocks in which the effects made a number that is not one.
func (s *Sound) Faults() uint64 { return s.engine.Faults() }
