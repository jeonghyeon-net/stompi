package rig

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
)

// The app sees what is on the tape, also when a foot recorded it, and it goes on in the
// looper of another preset.
func TestLoop(t *testing.T) {
	context, ok := context.Background(), check(t)
	rig, engine, _ := board(t, "level", "looper")
	ok(rig.Save(context, &proto.SaveRequest{Place: 0, Name: "With a looper"}))
	ok(rig.Add(context, &proto.AddRequest{Kind: "ping-pong"})) // from here on in stereo
	ok(rig.Save(context, &proto.SaveRequest{Place: 1, Name: "With another"}))
	presets(t, rig, 2)
	ok(rig.Load(context, &proto.PresetRequest{Place: 0}))

	frame, loud := 0, [2]float64{}
	// play has the engine run for a while, with a guitar or without, and then the app hear of it
	play := func(seconds, level float64) *proto.Block {
		loud = [2]float64{}
		for range int(seconds * effect.Rate / effect.Frames) {
			block := make([]int32, 2*effect.Frames)
			for i := range effect.Frames {
				block[2*i] = int32(level * math.Sin(float64(frame)*0.05) * (1 << 31))
				frame++
			}
			engine.Run(block, func([]float32) {})
			for i, v := range block {
				loud[i%2] = max(loud[i%2], math.Abs(float64(v)/(1<<31)))
			}
		}
		time.Sleep(250 * time.Millisecond)
		for _, block := range rig.state.Get().Chain {
			if block.Kind == "looper" {
				return block
			}
		}
		return nil
	}
	press := func(number byte) { rig.obey(message(controlChange, number, 127)) }

	if press(111); play(0.1, 0).Values[0] != loopStop {
		t.Error("an empty looper says that it plays")
	}
	if press(112); play(1, 0.2).Loop.GetSeconds() != 0 {
		t.Error("there is a loop while the first is recorded")
	}
	press(112)
	if loop := play(0.1, 0).Loop; math.Abs(float64(loop.GetSeconds())-1) > 0.01 || loop.Layered {
		t.Errorf("after a second there is %v", loop)
	}
	if rig.state.Get().Changed {
		t.Error("who plays a loop changes the preset")
	}
	press(112)
	if loop := play(1, 0.2).Loop; !loop.Layered || loop.Undone {
		t.Errorf("after an overdub there is %v", loop)
	}
	undo := target(proto.Target_LOOP_UNDO, 0)
	ok(rig.Do(context, undo))
	play(0.1, 0)
	if loop := play(1, 0).Loop; !loop.Undone || loud[0] < 0.15 || loud[0] > 0.25 {
		t.Errorf("undone there is %v, as loud as %.2f", loop, loud[0])
	}
	ok(rig.Do(context, undo))
	play(0.1, 0)
	if loop := play(1, 0).Loop; loop.Undone || loud[0] < 0.3 {
		t.Errorf("back again there is %v, as loud as %.2f", loop, loud[0])
	}
	for _, step := range []struct {
		place  uint32
		loop   bool
		turned float32
	}{{1, true, loopRedo}, {0, true, loopRedo}, {2, false, 0}, {1, true, loopStop}} {
		ok(rig.Load(context, &proto.PresetRequest{Place: step.place}))
		play(0.1, 0)
		block := play(1, 0)
		if (block != nil) != step.loop || step.loop && (block.Values[0] != step.turned || block.Loop.GetSeconds() == 0) {
			t.Errorf("preset %d: %v", step.place, block)
		}
		want := step.loop && step.turned != loopStop
		for side, level := range loud {
			if (level > 0.3) != want {
				t.Errorf("preset %d: side %d as loud as %.2f", step.place, side, level)
			}
		}
	}
	ok(rig.Save(context, &proto.SaveRequest{Place: 1, Name: "With another"}))
	if rig.presets[1].Chain[2].GetLoop() != nil {
		t.Error("a preset keeps the loop")
	}
	press(113)
	play(0.1, 0)
	press(112)
	if block := play(61, 0.1); block.Values[0] != loopPlay || block.Loop.GetSeconds() != 60 {
		t.Errorf("after a minute the looper has %v", block)
	}
}
