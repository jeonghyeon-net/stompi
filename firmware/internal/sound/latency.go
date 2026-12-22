//go:build tamago && latency

package sound

import (
	"log"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/board"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
	"github.com/jeonghyeon-net/stompi/firmware/internal/latency"
	"github.com/jeonghyeon-net/stompi/firmware/internal/pisound"
)

// Play measures how long the sound takes through the pedal without effects,
// instead of playing, in a build with -tags latency. A minute after the start it plays a
// quiet noise, louder each minute until it comes back, and tells the log. Then it is
// silent, so that a cable from the output to the input does not howl.
func (s *Sound) Play() error {
	stream, err := pisound.OpenAudio(48000, effect.Frames)
	if err != nil {
		return err
	}
	s.stream.Store(stream)
	board.Reserve()
	block := make([]int32, 2*effect.Frames)
	play := func(run func([]int32)) error {
		for start := time.Now(); time.Since(start) < time.Minute; {
			if err := stream.Read(block); err != nil {
				return err
			}
			run(block)
			if err := stream.Write(block); err != nil {
				return err
			}
		}
		return nil
	}
	for _, level := range []float64{-70, -60, -50, -40} {
		if err := play(func(block []int32) { clear(block) }); err != nil {
			return err
		}
		meter, lost := latency.New(level), s.Dropouts()
		if err := play(meter.Run); err != nil {
			return err
		}
		lost = s.Dropouts() - lost
		result := meter.Result()
		log.Printf("latency: at %.0f dBFS %d frames, %.2f ms, through %.1f dB, %.1f times as clear as chance, %d blocks lost",
			level, result.Frames, float64(result.Frames)*1000/effect.Rate, result.Decibels, result.Clear, lost)
		if result.Clear > 6 && lost == 0 {
			break
		}
	}
	for {
		if err := play(func(block []int32) { clear(block) }); err != nil {
			return err
		}
	}
}
