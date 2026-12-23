package rig

import (
	"slices"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	protobuf "google.golang.org/protobuf/proto"
)

// edited is a rig with a preset at place 1, and with changes in all of its scenes that
// were not saved: one is new, and the second one plays.
func edited(t *testing.T) *Rig {
	check := check(t)
	rig, _, _ := board(t, "level", "tape", "crunch")
	check(rig.Save(t.Context(), &proto.SaveRequest{Place: 1, Name: "Song"}))
	check(rig.Add(t.Context(), &proto.AddRequest{Kind: "plate", Place: 3}))
	check(rig.Remove(t.Context(), &proto.BlockRequest{Id: 3}))
	check(rig.Save(t.Context(), &proto.SaveRequest{Place: 2, Name: "Other"}))
	check(rig.Load(t.Context(), &proto.PresetRequest{Place: 1}))
	check(rig.SetTempo(t.Context(), &proto.SetTempoRequest{Tempo: 97}))
	check(rig.Add(t.Context(), &proto.AddRequest{Kind: "plate", Place: 1}))
	check(rig.SetScenes(t.Context(), &proto.SetScenesRequest{Scenes: []*proto.SceneFrom{{Name: "Verse"}, {Name: "Chorus"}, {Name: "Solo"}}}))
	check(rig.Bind(t.Context(), &proto.BindRequest{Binding: &proto.Binding{Slot: target(proto.Target_SWITCH, 2), Name: "Loud",
		Targets: []*proto.Target{target(proto.Target_CHOOSE_SCENE, 2), {Action: proto.Target_KNOB, Block: 2, Knob: 1, From: 10, To: 20}}}}))
	for scene, off := range []uint32{1, 2, 4} {
		check(rig.Do(t.Context(), target(proto.Target_CHOOSE_SCENE, scene)))
		check(rig.Switch(t.Context(), &proto.SwitchRequest{Id: off, On: false}))
		check(rig.Set(t.Context(), &proto.SetRequest{Id: 1, Value: float32(scene + 1), Reach: proto.Reach_ACTIVE}))
	}
	check(rig.Set(t.Context(), &proto.SetRequest{Id: 3, Value: 71}))
	check(rig.Do(t.Context(), target(proto.Target_CHOOSE_SCENE, 1)))
	return rig
}

// tour is how the board is, in each of its scenes, the one that plays first.
func (r *Rig) tour(t *testing.T) (all []*proto.RigState) {
	t.Helper()
	now := int(r.state.Get().Stage.Scene)
	for scene := range r.state.Get().Stage.Scenes {
		check(t)(r.Do(t.Context(), target(proto.Target_CHOOSE_SCENE, (now+scene)%len(r.kept))))
		state := protobuf.CloneOf(r.state.Get())
		state.Stage.Boards, state.Stage.Pressed, state.Stage.Presses, state.Full = nil, nil, nil, 0
		all = append(all, state)
	}
	check(t)(r.Do(t.Context(), target(proto.Target_CHOOSE_SCENE, now)))
	return all
}

func same(one, other []*proto.RigState) bool {
	return slices.EqualFunc(one, other, func(one, other *proto.RigState) bool { return protobuf.Equal(one, other) })
}

// A board that was not saved comes back as it was in every scene after a foot has loaded
// another preset, and is still not saved.
func TestUnsavedBoardReturns(t *testing.T) {
	check := check(t)
	rig := edited(t)
	before := rig.tour(t)
	if len(before) != 3 || !before[0].Changed || before[0].Stage.Scene != 1 {
		t.Fatalf("the board is not as it shall be: %v", before[0])
	}
	if _, err := rig.Recover(t.Context(), nil); err == nil {
		t.Error("a board came back that never went")
	}
	rig.obey(message(programChange, 2))
	rig.obey(message(programChange, 1)) // which was not changed, and leaves nothing
	state := rig.state.Get()
	if boards := state.Stage.Boards; state.Preset != 1 || state.Changed || boards.Count != 3 || boards.Unsaved != 1 || boards.Preset != 1 {
		t.Fatalf("preset %d, %v", state.Preset, boards)
	}
	check(rig.Recover(t.Context(), nil))
	if after := rig.tour(t); !same(before, after) {
		t.Errorf("before %v\nafter %v", before, after)
	}
	if _, err := rig.Recover(t.Context(), nil); err == nil {
		t.Error("the board came back twice")
	}
	// a block that comes later has a number of its own
	check(rig.Add(t.Context(), &proto.AddRequest{Kind: "level"}))
	if id := rig.state.Get().Chain[0].Id; id != 5 {
		t.Errorf("the new block is %d", id)
	}
}

// Two boards that were not saved take the place of each other.
func TestUnsavedBoardsTakeTurns(t *testing.T) {
	check := check(t)
	rig := edited(t)
	first := rig.tour(t)
	check(rig.Load(t.Context(), &proto.PresetRequest{Place: 2}))
	check(rig.Set(t.Context(), &proto.SetRequest{Id: 1, Value: 5}))
	second := rig.tour(t)
	for _, want := range [][]*proto.RigState{first, second, first} {
		check(rig.Recover(t.Context(), nil))
		if !same(rig.tour(t), want) {
			t.Fatalf("preset %d is not as it was", want[0].Preset)
		}
	}
}

// What only sounds while a foot is on a switch does not come back, and neither does it
// change anything once the foot goes.
func TestUnsavedBoardWithoutTheFoot(t *testing.T) {
	check := check(t)
	rig := edited(t)
	check(rig.Bind(t.Context(), &proto.BindRequest{Binding: &proto.Binding{Slot: target(proto.Target_SWITCH, 0), Momentary: true,
		Targets: []*proto.Target{{Action: proto.Target_BLOCK, Block: 1, From: 1, To: 0}}}}))
	check(rig.Do(t.Context(), target(proto.Target_SET_MODE, int(proto.Mode_STOMP))))
	before := rig.tour(t)
	rig.obey(message(controlChange, 20, 127))
	if rig.stands() == "||.|" {
		t.Fatal("the switch does nothing")
	}
	check(rig.Load(t.Context(), &proto.PresetRequest{Place: 2}))
	check(rig.Recover(t.Context(), nil))
	rig.obey(message(controlChange, 20, 0))
	for i, after := range rig.tour(t) {
		if !slices.EqualFunc(before[i].Chain, after.Chain, func(one, other *proto.Block) bool { return protobuf.Equal(one, other) }) {
			t.Errorf("before %v\nafter %v", before[i].Chain, after.Chain)
		}
	}
}

// The board goes with its preset, and stays when that is deleted.
func TestUnsavedBoardFollowsItsPreset(t *testing.T) {
	check := check(t)
	rig := edited(t)
	check(rig.Load(t.Context(), &proto.PresetRequest{Place: 2}))
	place := func() int32 { return rig.state.Get().Stage.Boards.Preset }
	check(rig.MovePreset(t.Context(), &proto.MovePresetRequest{From: 2, To: 1}))
	if place() != 2 || rig.state.Get().Preset != 1 {
		t.Errorf("the board is of preset %d, and %d plays", place(), rig.state.Get().Preset)
	}
	check(rig.Delete(t.Context(), &proto.PresetRequest{Place: 2}))
	if place() != -1 {
		t.Errorf("the board is of preset %d", place())
	}
	check(rig.Recover(t.Context(), nil))
	if state := rig.state.Get(); state.Preset != -1 || !state.Changed || len(state.Chain) != 4 {
		t.Errorf("the board is %v", state)
	}
}
