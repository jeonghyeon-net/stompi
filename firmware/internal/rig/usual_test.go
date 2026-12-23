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

// A new block takes a switch that has nothing to do, and the others stay where the foot knows them.
func TestSwitchesStay(t *testing.T) {
	check := check(t)
	folder := t.TempDir()
	rig, _, _ := open(t, folder)
	put := func(kind string, place int, more *proto.AddRequest) {
		t.Helper()
		more.Kind, more.Place = kind, uint32(place)
		check(rig.Add(t.Context(), more))
	}
	switches := func(what string, want ...uint32) {
		t.Helper()
		var have []uint32
		for number := range want {
			have = append(have, rig.binding(proto.Target_SWITCH, number).GetTargets()[0].GetBlock())
		}
		if !slices.Equal(have, want) || rig.binding(proto.Target_SWITCH, len(want)) != nil {
			t.Errorf("%s: the switches have the blocks %v, not %v", what, have, want)
		}
	}
	for place, kind := range []string{"noise-gate", "overdrive", "crunch", "plate"} {
		put(kind, place, &proto.AddRequest{})
	}
	switches("at first", 1, 2, 4)
	put("tape", 3, &proto.AddRequest{})
	switches("an echo before the reverb", 1, 2, 4, 5)
	put("wah", 0, &proto.AddRequest{})
	switches("a wah before all", 1, 2, 4, 5, 6)
	check(rig.Move(t.Context(), &proto.MoveRequest{Id: 5, Place: 0}))
	switches("moved", 1, 2, 4, 5, 6)
	check(rig.Choose(t.Context(), &proto.ChooseRequest{Id: 2, File: "other"}))
	switches("another file", 1, 7, 4, 5, 6)
	put("distortion", 0, &proto.AddRequest{Replace: 7})
	switches("replaced", 1, 8, 4, 5, 6)
	put("overdrive", 0, &proto.AddRequest{Replace: 8, Id: 7})
	switches("and back", 1, 7, 4, 5, 6)
	check(rig.Remove(t.Context(), &proto.BlockRequest{Id: 1}))
	if rig.binding(proto.Target_SWITCH, 0).GetTargets()[0].GetBlock() != 6 {
		t.Error("the one without a switch has not got the free one")
	}
	put("noise-gate", 0, &proto.AddRequest{Id: 1})
	switches("removed and back", 1, 7, 4, 5, 6)
	check(rig.Save(t.Context(), &proto.SaveRequest{Place: 3, Name: "Song"}))
	rig.later.Write()
	rig, _, _ = open(t, folder)
	switches("after a start", 1, 7, 4, 5, 6)

	// one from before the switches had their blocks
	rig.presets[3].Switches = nil
	clear(rig.ahead)
	check(rig.Load(t.Context(), &proto.PresetRequest{Place: 3}))
	var order []uint32
	for _, block := range rig.state.Get().Chain {
		if block.Kind != "crunch" {
			order = append(order, block.Id)
		}
	}
	switches("an old preset", order...)
}

// A scene that was deleted comes back as it was, also when only one was left.
func TestDeletedSceneReturns(t *testing.T) {
	check := check(t)
	rig, _, _ := board(t, "level", "level")
	arrange := func(all ...*proto.SceneFrom) {
		t.Helper()
		check(rig.SetScenes(t.Context(), &proto.SetScenesRequest{Scenes: all}))
	}
	scene := func(number int) (string, float32) {
		t.Helper()
		check(rig.Do(t.Context(), target(proto.Target_CHOOSE_SCENE, number)))
		return rig.stands(), rig.chain.Slot(2).Get(0)
	}
	arrange(&proto.SceneFrom{Name: "Verse"}, &proto.SceneFrom{Name: "Solo"})
	scene(1)
	check(rig.Switch(t.Context(), &proto.SwitchRequest{Id: 1, On: false}))
	check(rig.Set(t.Context(), &proto.SetRequest{Id: 2, Value: 6, Reach: proto.Reach_ACTIVE}))
	arrange(&proto.SceneFrom{Name: "Verse"})
	if knobs := rig.state.Get().Stage.Knobs; len(knobs) != 0 {
		t.Errorf("with one scene %v differ", knobs)
	}
	arrange(&proto.SceneFrom{Name: "Solo", From: mostScenes}, &proto.SceneFrom{Name: "Verse"})
	if stage := rig.state.Get().Stage; !slices.Equal(stage.Scenes, []string{"Solo", "Verse"}) || stage.Scene != 1 || len(stage.Knobs) != 1 {
		t.Errorf("the solo is back: %v", stage)
	}
	if on, level := scene(0); on != ".|" || level != 6 {
		t.Errorf("the solo is %s, %v", on, level)
	}
	if on, level := scene(1); on != "||" || level != 0 {
		t.Errorf("the verse is %s, %v", on, level)
	}
	for _, name := range []string{"Solo", "Bridge"} { // there again, and never there
		wrong := []*proto.SceneFrom{{Name: "Verse"}, {Name: name, From: mostScenes}}
		if _, err := rig.SetScenes(t.Context(), &proto.SetScenesRequest{Scenes: wrong}); err == nil {
			t.Errorf("%s came back", name)
		}
	}
}
