package rig

import (
	"context"
	"testing"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/midi"
)

func tread(rig *Rig, values ...byte) {
	for _, value := range values {
		rig.obey(message(controlChange, 11, value))
	}
}

// A pedal that moved a wah and stands anywhere does not make a sound softer that comes with
// another preset or an edit. It gets hold of the volume when it passes where that is.
func TestVolumeWaits(t *testing.T) {
	context, ok := context.Background(), check(t)
	rig, _, _ := board(t, "overdrive")
	ok(rig.Save(context, &proto.SaveRequest{Place: 1, Name: "plain"}))
	ok(rig.Save(context, &proto.SaveRequest{Place: 2, Name: "plain too"}))
	ok(rig.Add(context, &proto.AddRequest{Kind: "wah"}))
	mode := knobOf(rig, 2, "mode")
	ok(rig.Set(context, &proto.SetRequest{Id: 2, Param: mode, Value: 2}))
	ok(rig.Save(context, &proto.SaveRequest{Place: 0, Name: "wah"}))
	want := func(what string, wanted float32, waits bool) {
		t.Helper()
		rig.sync(func(*proto.RigState) {})
		stage := rig.state.Get().Stage
		if stage.Volume != volume(rig) || stage.Volume < wanted-0.01 || stage.Volume > wanted+0.01 || stage.Waits != waits {
			t.Errorf("%s: the volume is %v, the app sees %v and waits %v, want %v and %v", what, volume(rig), stage.Volume, stage.Waits, wanted, waits)
		}
	}
	load := func(place int) { ok(rig.Load(context, &proto.PresetRequest{Place: uint32(place)})) }
	for _, heel := range []byte{0, 30} {
		load(0)
		tread(rig, 0, 40, 90, 127, 60, heel)
		want("the wah", 1, false)
		load(1)
		want("a preset without a wah", 1, true)
		tread(rig, heel+1, heel, heel+2)
		want("the pedal trembles", 1, true)
		tread(rig, 64)
		want("half way", 1, true)
		tread(rig, 125, 64)
		want("it was at the toe", 0.5, false)
		load(2)
		want("the next preset, in which it is the volume too", 0.5, false)
		load(0)
		want("the wah again", 1, false)
		ok(rig.Set(context, &proto.SetRequest{Id: 2, Param: mode, Value: 0}))
		want("the wah listens to the guitar now", 1, true)
		load(0)
		ok(rig.Remove(context, &proto.BlockRequest{Id: 2}))
		want("the wah was removed", 1, true)
	}

	// one that is bound to the volume has its own ends
	load(0)
	tread(rig, 127, 64)
	bind(t, rig, true, &proto.Binding{Slot: target(proto.Target_EXPRESSION, 0), Targets: []*proto.Target{{Action: proto.Target_VOLUME, From: 0.2, To: 0.6}}})
	want("bound", 1, true)
	tread(rig, 30)
	want("away from where the volume is", 1, true)
	tread(rig, 127)
	want("at the toe", 0.6, false)
	tread(rig, 0)
	load(1)
	want("bound everywhere it stays", 0.2, false)
	// the app brings it back, and a pedal at rest does not take it away
	ok(rig.Do(context, &proto.Target{Action: proto.Target_VOLUME, To: 1}))
	tread(rig, 1, 0, 2)
	want("the app", 1, true)
}

// A new pedal that only trembles moves nothing.
func TestVolumeOfNewPedal(t *testing.T) {
	rig, _, _ := board(t, "overdrive")
	if tread(rig, 3, 4, 3, 5); volume(rig) != 1 {
		t.Errorf("it trembles, and the volume is %v", volume(rig))
	}
	if tread(rig, 20); volume(rig) > 0.2 {
		t.Errorf("it moves, and the volume is %v", volume(rig))
	}
}

// Of two pedals for the volume only the one that has it moves it, and the app knows which.
func TestVolumeOfTwoPedals(t *testing.T) {
	rig, _, _ := board(t, "overdrive")
	tread(rig, 80, 90)
	rig.obey(message(controlChange, 7, 50))
	rig.obey(message(controlChange, 7, 60))
	rig.sync(func(*proto.RigState) {})
	if treads := rig.state.Get().Stage.Treads; len(treads) != 2 || !treads[0].Waits || treads[1].Waits {
		t.Errorf("the pedals are %v", treads)
	}
}

// A pedal at its heel trembles, and the block that it switches does not.
func TestHeel(t *testing.T) {
	rig, _, _ := board(t, "wah")
	bind(t, rig, false, &proto.Binding{Slot: target(proto.Target_EXPRESSION, 0), Targets: []*proto.Target{toBlock(1, 0, 1)}})
	for _, one := range []struct {
		values []byte
		on     bool
	}{{[]byte{60}, true}, {[]byte{0, 60}, true}, {[]byte{3, 4, 3, 5}, true}, {[]byte{2}, false}, {[]byte{3, 2, 4, 6, 3}, false}, {[]byte{7}, true}} {
		times, before := 0, rig.chain.Slot(1).On()
		for _, value := range one.values {
			tread(rig, value)
			if on := rig.chain.Slot(1).On(); on != before {
				times, before = times+1, on
			}
		}
		if rig.chain.Slot(1).On() != one.on || times > 2 {
			t.Errorf("after %v it is on: %v, switched %d times", one.values, rig.chain.Slot(1).On(), times)
		}
	}
	times, before := 0, true
	for i := range 100 {
		tread(rig, byte(2+i%2))
		if on := rig.chain.Slot(1).On(); on != before {
			times, before = times+1, on
		}
	}
	if times != 1 {
		t.Errorf("a pedal that trembles switched it %d times", times)
	}
}

// A switch that is bound to a scene goes on playing that one when the scenes are moved or
// copied, and nothing when it is deleted.
func TestScenesTakeBindings(t *testing.T) {
	context, ok := context.Background(), check(t)
	rig, _, _ := board(t, "level", "overdrive")
	scenes := func(all ...*proto.SceneFrom) {
		t.Helper()
		ok(rig.SetScenes(context, &proto.SetScenesRequest{Scenes: all}))
	}
	from := func(from uint32, name string) *proto.SceneFrom { return &proto.SceneFrom{From: from, Name: name} }
	scenes(from(0, "Verse"), from(0, "Chorus"), from(0, "Solo"))
	ok(rig.Do(context, target(proto.Target_SET_MODE, int(proto.Mode_STOMP))))
	bind(t, rig, false, &proto.Binding{Slot: target(proto.Target_SWITCH, 0), Targets: []*proto.Target{target(proto.Target_CHOOSE_SCENE, 2)}})
	bind(t, rig, false, &proto.Binding{Slot: target(proto.Target_SWITCH, 1), Targets: []*proto.Target{target(proto.Target_CHOOSE_SCENE, 1), toKnob(1, 0, 6)}})
	want := func(what, first, second string) {
		t.Helper()
		switches := rig.state.Get().Stage.Switches
		if switches[0].Name != first || switches[1].Name != second {
			t.Errorf("%s: the switches are %q and %q, want %q and %q", what, switches[0].Name, switches[1].Name, first, second)
		}
	}
	want("bound", "Solo", "Chorus")
	scenes(from(2, "Solo"), from(0, "Verse"), from(1, "Chorus"))
	want("Solo comes first", "Solo", "Chorus")
	if stomp(rig, 0); rig.kept[rig.scene].Name != "Solo" {
		t.Errorf("the switch plays %s", rig.kept[rig.scene].Name)
	}
	scenes(from(0, "Quiet solo"), from(0, "Solo"), from(1, "Verse"), from(2, "Chorus"))
	want("a copy in front", "Solo", "Chorus")
	if rig.scene != 1 {
		t.Errorf("scene %d plays, and not Solo", rig.scene)
	}
	scenes(from(1, "End"), from(1, "End again"), from(3, "Chorus"))
	want("a new name for it and its copy", "End", "Chorus")
	stomp(rig, 1)
	stomp(rig, 1) // and back to the one before
	if name := rig.kept[rig.scene].Name; name != "End" {
		t.Errorf("back to %s", name)
	}

	// held while the scenes change
	bind(t, rig, false, &proto.Binding{Slot: target(proto.Target_SWITCH, 1), Momentary: true, Targets: []*proto.Target{target(proto.Target_CHOOSE_SCENE, 2), toKnob(1, 0, 6)}})
	rig.obey(message(controlChange, 81, 127))
	scenes(from(2, "Chorus"), from(0, "End"), from(1, "End again"))
	rig.obey(message(controlChange, 81, 0))
	if name := rig.kept[rig.scene].Name; name != "End" {
		t.Errorf("the switch was let go, and %s plays", name)
	}
	want("moved while held", "End", "Chorus")

	scenes(from(1, "End"), from(2, "End again"))
	want("Chorus deleted", "End", "Level") // what is left for the second switch
	scenes(from(1, "End again"))
	if len(rig.bindings) != 1 || rig.bindings[0].Slot.Number != 1 {
		t.Errorf("End deleted: %v", rig.bindings)
	}
	ok(rig.Save(context, &proto.SaveRequest{Name: "song"}))
	ok(rig.Load(context, &proto.PresetRequest{}))
	stomp(rig, 0)
	stomp(rig, 0)
	if rig.scene != 0 {
		t.Errorf("scene %d plays", rig.scene)
	}
}

// The foot goes from a switch whatever another controller, or the same one by another way,
// sends at that time.
func TestReleaseCounts(t *testing.T) {
	context, ok := context.Background(), check(t)
	rig, _, _ := board(t, "overdrive")
	ok(rig.Switch(context, &proto.SwitchRequest{Id: 1}))
	ok(rig.Do(context, target(proto.Target_SET_MODE, int(proto.Mode_STOMP))))
	bind(t, rig, false, &proto.Binding{Slot: target(proto.Target_SWITCH, 0), Momentary: true, Targets: []*proto.Target{toBlock(1, 0, 1)}})
	begin := time.Now()
	for _, one := range []struct {
		at     int // ms
		source string
		value  byte
		on     bool
		held   int
	}{
		{0, "usb", 127, true, 1}, {15, "bluetooth", 127, true, 1}, {1000, "bluetooth", 0, true, 1}, {1001, "usb", 0, false, 0},
		{3000, "usb", 127, true, 1}, {3015, "bluetooth", 127, true, 1}, {3500, "usb", 0, false, 0}, {3515, "bluetooth", 0, false, 0},
		{5000, "first", 127, true, 1}, {6000, "second", 127, true, 2}, {6100, "first", 0, false, 1}, {6150, "second", 0, false, 0},
	} {
		at := begin.Add(time.Duration(one.at) * time.Millisecond)
		rig.obey(arrival{source: one.source, message: midi.Message{Status: controlChange, Data: [2]byte{80, one.value}}, at: at})
		if on := rig.chain.Slot(1).On(); on != one.on || len(rig.pressed) != one.held {
			t.Errorf("after %d ms: on %v, %d held", one.at, on, len(rig.pressed))
		}
	}
	// the app may begin to learn meanwhile
	rig.obey(message(controlChange, 80, 127))
	lesson := &learner{heard: make(chan heard, 8)}
	rig.learner.Store(lesson)
	rig.obey(message(controlChange, 80, 0))
	if rig.chain.Slot(1).On() || len(lesson.heard) != 0 {
		t.Errorf("let go while the app learns: on %v, %d heard", rig.chain.Slot(1).On(), len(lesson.heard))
	}
}

// What a switch does only while a foot is on it is not saved.
func TestSaveWhileHeld(t *testing.T) {
	context, ok := context.Background(), check(t)
	rig, _, _ := board(t, "level", "overdrive", "delay")
	ok(rig.SetScenes(context, &proto.SetScenesRequest{Scenes: []*proto.SceneFrom{{}, {}}}))
	ok(rig.Switch(context, &proto.SwitchRequest{Id: 3}))
	ok(rig.Do(context, target(proto.Target_SET_MODE, int(proto.Mode_STOMP))))
	bind(t, rig, false, &proto.Binding{Slot: target(proto.Target_SWITCH, 0), Momentary: true, Targets: []*proto.Target{toKnob(1, 0, 6), toBlock(2, 1, 0), toBlock(3, 0, 1)}})
	is := func(what string, level float32, stands string) {
		t.Helper()
		if state := rig.state.Get(); rig.chain.Slot(1).Get(0) != level || rig.stands() != stands || state.Changed || len(state.Stage.Knobs) != 0 {
			t.Errorf("%s: the level is %v, %s, changed %v, %d knobs differ", what, rig.chain.Slot(1).Get(0), rig.stands(), state.Changed, len(state.Stage.Knobs))
		}
	}
	rig.obey(message(controlChange, 80, 127))
	ok(rig.Save(context, &proto.SaveRequest{Name: "song"}))
	is("held", 6, "|.|")
	rig.obey(message(controlChange, 80, 0))
	is("let go", 0, "||.")
	stomp(rig, 28) // the next scene
	stomp(rig, 29) // and back
	is("after another scene", 0, "||.")
	ok(rig.Load(context, &proto.PresetRequest{}))
	is("loaded", 0, "||.")
}
