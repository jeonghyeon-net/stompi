//go:build tamago

package sound

import "github.com/jeonghyeon-net/stompi/firmware/internal/pisound"

// Play passes the sound through, block by block.
func (s *Sound) Play() error {
	stream, err := pisound.OpenAudio(48000, 64)
	if err != nil {
		return err
	}
	block := make([]int32, 2*64)
	for {
		if err := stream.Read(block); err != nil {
			return err
		}
		for i := 0; i < len(block); i += 2 {
			block[i+1] = block[i] // a guitar cable has the left channel only
		}
		if err := stream.Write(block); err != nil {
			return err
		}
		s.dropouts.Store(stream.Overruns() + stream.Underruns())
	}
}

// Dropouts counts the blocks that came or went too late.
func (s *Sound) Dropouts() uint64 { return s.dropouts.Load() }
