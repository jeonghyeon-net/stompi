//go:build tamago

package sound

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/board"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
	"github.com/jeonghyeon-net/stompi/firmware/internal/latency"
	"github.com/jeonghyeon-net/stompi/firmware/internal/pisound"
	"google.golang.org/protobuf/types/known/emptypb"
)

// frames is the size of a block. The sound comes out two blocks after it went
// in, so 32 make 1.3 ms. The converters take no less.
const frames = effect.Frames

// MeasureLatency hears its own noise come back through a cable.
func (s *Sound) MeasureLatency(context.Context, *emptypb.Empty) (*proto.Latency, error) {
	meter := latency.New(-40)
	if !s.meter.CompareAndSwap(nil, meter) {
		return nil, errors.New("the pedal is measuring already")
	}
	time.Sleep(2 * time.Second)
	s.meter.Store(nil)
	time.Sleep(10 * time.Millisecond) // for the block that still had it
	result := meter.Result()
	log.Printf("latency: %d frames, through %.1f dB, %.1f times as clear as chance", result.Frames, result.Decibels, result.Clear)
	if result.Clear < 6 {
		return nil, errors.New("nothing came back: connect the output to the input with a cable")
	}
	return &proto.Latency{Milliseconds: float32(result.Frames) * 1000 / effect.Rate}, nil
}

// Play runs the sound, block by block.
func (s *Sound) Play() error {
	stream, err := pisound.OpenAudio(48000, frames)
	if err != nil {
		return err
	}
	s.stream.Store(stream)
	board.Reserve()
	block := make([]int32, 2*frames)
	// the converters set the rate, so it is measured once to be sure of it
	start, counted := time.Now(), 0
	for {
		if err := stream.Read(block); err != nil {
			return err
		}
		if meter := s.meter.Load(); meter != nil {
			meter.Run(block)
		} else {
			s.engine.Run(block, s.listen)
		}
		if err := stream.Write(block); err != nil {
			return err
		}
		if counted += frames; counted == 5*48000 {
			log.Printf("audio: %.0f frames a second", float64(counted)/time.Since(start).Seconds())
		}
	}
}
