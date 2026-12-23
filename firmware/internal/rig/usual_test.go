package rig

import (
	"slices"
	"testing"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
)

// An expression pedal that nobody taught may tell its position with two numbers.
func TestFinePositions(t *testing.T) {
	rig, _, _ := board(t, "overdrive")
	last := float32(2)
	for _, value := range []byte{127, 100, 80, 60, 40} {
		coarse := message(controlChange, 11, value)
		rig.obey(coarse)
		there := volume(rig)
		if there >= last {
			t.Errorf("at %d the volume is %v, after %v", value, there, last)
		}
		last = there
		for _, finer := range []byte{127 - value, 30} {
			fine := message(controlChange, 43, finer)
			fine.at = coarse.at.Add(2 * time.Millisecond)
			if rig.obey(fine); volume(rig) != there {
				t.Errorf("the finer position %d moves the volume from %v to %v", finer, there, volume(rig))
			}
		}
	}
}

// What an instrument sends beside its programs moves nothing.
func TestBanksAndModesAreNoFeet(t *testing.T) {
	check := check(t)
	rig, _, pedal := board(t, "overdrive")
	check(rig.Do(t.Context(), target(proto.Target_SET_MODE, int(proto.Mode_STOMP))))
	before := volume(rig)
	for _, number := range []byte{0, 32, 6, 38, 98, 99, 100, 101, 120, 121, 123, 127} {
		for _, value := range []byte{127, 40, 3, 0, 127} {
			rig.obey(message(controlChange, number, value))
		}
		if volume(rig) != before || pedal.Bypassed() {
			t.Errorf("control change %d: volume %v, bypassed %v", number, volume(rig), pedal.Bypassed())
		}
	}
}

// A block that gets a switch of its own is on that one only, and the block that was there goes where it was.
func TestUsualSwitches(t *testing.T) {
	check := check(t)
	rig, _, _ := board(t, "noise-gate", "overdrive", "crunch", "tape", "plate")
	check(rig.Do(t.Context(), target(proto.Target_SET_MODE, int(proto.Mode_STOMP))))
	switches := func(want ...uint32) {
		t.Helper()
		var have []uint32
		for _, drawn := range rig.state.Get().Stage.Switches {
			have = append(have, drawn.Target.GetBlock())
		}
		if !slices.Equal(have, want) {
			t.Errorf("the switches have the blocks %v, not %v", have, want)
		}
	}
	bind := func(number int, targets ...*proto.Target) {
		t.Helper()
		check(rig.Bind(t.Context(), &proto.BindRequest{Binding: &proto.Binding{Slot: target(proto.Target_SWITCH, number), Targets: targets}}))
	}
	switches(1, 2, 4, 5)
	bind(1, &proto.Target{Action: proto.Target_BLOCK, Block: 4})
	switches(1, 4, 2, 5)
	bind(1)
	switches(1, 2, 4, 5)
	bind(7, &proto.Target{Action: proto.Target_BLOCK, Block: 4}) // which this controller has not
	switches(1, 2, 4, 5)
	bind(7)
	// one that does more leaves the block its own
	bind(0, &proto.Target{Action: proto.Target_BLOCK, Block: 2}, target(proto.Target_TAP, 0))
	switches(2, 2, 4, 5)
	check(rig.Configure(t.Context(), &proto.Controls{Switches: 6}))
	switches(2, 2, 4, 5, 1, 0)
}

// The app sees that a foot arrived, also where it has nothing to do.
func TestArrivals(t *testing.T) {
	check := check(t)
	rig, _, _ := board(t, "overdrive")
	arrived := func(action proto.Target_Action, number, presses uint32) {
		t.Helper()
		stage := rig.state.Get().Stage
		if stage.Pressed.GetAction() != action || stage.Pressed.GetNumber() != number || stage.GetPresses() != presses {
			t.Errorf("arrived %v, %d presses, not %v %d, %d", stage.Pressed, stage.GetPresses(), action, number, presses)
		}
	}
	check(rig.Do(t.Context(), target(proto.Target_SET_MODE, int(proto.Mode_SCENE))))
	arrived(proto.Target_NOTHING, 0, 0)
	rig.obey(message(controlChange, 22, 127)) // a scene that is not there
	rig.obey(message(controlChange, 22, 0))
	arrived(proto.Target_SWITCH, 2, 1)
	rig.obey(message(programChange, 0)) // the one that plays
	arrived(proto.Target_SWITCH, 0, 2)
	check(rig.Do(t.Context(), target(proto.Target_SET_MODE, int(proto.Mode_PRESET))))
	rig.obey(message(programChange, 7)) // an empty place
	arrived(proto.Target_SWITCH, 3, 3)
	rig.obey(message(controlChange, 64, 127))
	arrived(proto.Target_TAP, 0, 4)

	if treads := rig.state.Get().Stage.Treads; len(treads) != 0 {
		t.Errorf("nobody moved the pedals %v", treads)
	}
	for _, value := range []byte{0, 60, 127} {
		rig.obey(message(controlChange, 11, value))
	}
	rig.sync(func(*proto.RigState) {})
	if treads := rig.state.Get().Stage.Treads; len(treads) != 1 || treads[0].Number != 0 || treads[0].Position != 1 {
		t.Errorf("the pedal at its toe is at %v", treads)
	}
	arrived(proto.Target_TAP, 0, 4)
}
