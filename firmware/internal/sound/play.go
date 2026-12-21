//go:build tamago

package sound

import "github.com/jeonghyeon-net/stompi/firmware/internal/pisound"

// frames is the size of a block: 64 frames, 1.3 ms.
const frames = 64

// Play runs the sound, block by block.
func (s *Sound) Play() error {
	stream, err := pisound.OpenAudio(48000, frames)
	if err != nil {
		return err
	}
	block := make([]int32, 2*frames)
	for {
		if err := stream.Read(block); err != nil {
			return err
		}
		s.engine.Run(block, s.listen)
		if err := stream.Write(block); err != nil {
			return err
		}
		s.dropouts.Store(stream.Overruns() + stream.Underruns())
	}
}

// Dropouts counts the blocks that came or went too late.
func (s *Sound) Dropouts() uint64 { return s.dropouts.Load() }
