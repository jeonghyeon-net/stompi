package rig

import (
	"context"
	"math"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
)

// A block that moves, or gives its place to another one, leaves no click for the delay
// behind it to repeat.
func TestMoveDoesNotClick(t *testing.T) {
	rig, engine, _ := board(t, "delay", "boost")
	frame := 0
	var before [2]float64
	play := func(blocks int) (bend float64) {
		for range blocks {
			block := make([]int32, 2*effect.Frames)
			for i := range effect.Frames {
				block[2*i] = int32(0.3 * math.Sin(2*math.Pi*100*float64(frame)/effect.Rate) * (1 << 31))
				frame++
			}
			engine.Run(block, func([]float32) {})
			for i := range effect.Frames {
				now := float64(block[2*i]) / (1 << 31)
				bend = max(bend, math.Abs(now-2*before[1]+before[0]))
				before = [2]float64{before[1], now}
			}
		}
		return bend
	}
	play(1500)
	for _, change := range []struct {
		what string
		do   func() error
	}{
		{"to the front", func() error {
			_, err := rig.Move(context.Background(), &proto.MoveRequest{Id: 2, Place: 0})
			return err
		}},
		{"to the end", func() error {
			_, err := rig.Move(context.Background(), &proto.MoveRequest{Id: 2, Place: 1})
			return err
		}},
		{"replaced", func() error {
			_, err := rig.Add(context.Background(), &proto.AddRequest{Kind: "overdrive", Replace: 2})
			return err
		}},
	} {
		if err := change.do(); err != nil {
			t.Fatal(err)
		}
		if bend := play(1500); bend > 0.0025 {
			t.Errorf("%s: a bend of %.4f", change.what, bend)
		}
	}
}
