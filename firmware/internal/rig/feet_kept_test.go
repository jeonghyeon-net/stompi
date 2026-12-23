package rig

import (
	"context"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
	"github.com/jeonghyeon-net/stompi/firmware/internal/midi"
)

// stomp presses a switch and lets it go.
func stomp(rig *Rig, number byte) {
	rig.obey(message(controlChange, 80+number, 127))
	rig.obey(message(controlChange, 80+number, 0))
}

func toKnob(block uint32, from, to float32) *proto.Target {
	return &proto.Target{Action: proto.Target_KNOB, Block: block, From: from, To: to}
}

func toBlock(block uint32, from, to float32) *proto.Target {
	return &proto.Target{Action: proto.Target_BLOCK, Block: block, From: from, To: to}
}

// song is a board of a level and an overdrive with three scenes, in the mode for blocks.
// The first switch is a lead: louder, and without the overdrive.
func song(t *testing.T) *Rig {
	context, ok := context.Background(), check(t)
	rig, _, _ := board(t, "level", "overdrive", "level")
	ok(rig.SetScenes(context, &proto.SetScenesRequest{Scenes: []*proto.SceneFrom{{}, {}, {}}}))
	ok(rig.Do(context, target(proto.Target_SET_MODE, int(proto.Mode_STOMP))))
	bind(t, rig, false, &proto.Binding{Slot: target(proto.Target_SWITCH, 0), Targets: []*proto.Target{toKnob(1, 0, 6), toBlock(2, 1, 0)}})
	return rig
}

func expect(t *testing.T, rig *Rig, what string, level float32, stands string) {
	t.Helper()
	if value := rig.chain.Slot(1).Get(0); value != level || rig.stands() != stands {
		t.Errorf("%s: the level is %v and %s, want %v and %s", what, value, rig.stands(), level, stands)
	}
}

// What a switch did to a knob is gone with the next scene, also to one that is the same in
// all of them. The app's own changes stay.
func TestFootIsForgotten(t *testing.T) {
	context, ok := context.Background(), check(t)
	rig := song(t)
	stomp(rig, 0)
	expect(t, rig, "with the lead", 6, "|.|")
	rig.obey(message(controlChange, 108, 127))
	expect(t, rig, "in the next scene", 0, "|||")
	if rig.state.Get().Stage.Switches[0].On {
		t.Error("the light of the lead stays on")
	}
	rig.obey(message(controlChange, 109, 127))
	expect(t, rig, "back in the first", 0, "|||")
	stomp(rig, 0)
	ok(rig.Do(context, target(proto.Target_CHOOSE_SCENE, 0)))
	expect(t, rig, "the same scene again", 0, "|||")
	stomp(rig, 0)
	ok(rig.Set(context, &proto.SetRequest{Id: 1, Value: 3}))
	rig.obey(message(controlChange, 108, 127))
	expect(t, rig, "after the app turned the knob", 3, "|||")
	// only in this scene: the others keep what was edited, not what the foot did
	stomp(rig, 0)
	ok(rig.Set(context, &proto.SetRequest{Id: 1, Value: 5, Reach: proto.Reach_ACTIVE}))
	rig.obey(message(controlChange, 108, 127))
	expect(t, rig, "in a scene that the app did not edit", 3, "|||")
	ok(rig.Do(context, target(proto.Target_CHOOSE_SCENE, 1)))
	expect(t, rig, "in the one that it did", 5, "|||")
	// another file makes another block, which knows the edited value too
	ok(rig.Set(context, &proto.SetRequest{Id: 1, Value: 1, Reach: proto.Reach_ALL}))
	stomp(rig, 0)
	ok(rig.Choose(context, &proto.ChooseRequest{Id: 1}))
	rig.obey(message(controlChange, 108, 127))
	if value := rig.chain.Slots[0].Get(0); value != 1 {
		t.Errorf("after another file the next scene has %v", value)
	}
}

// Saving keeps what is heard in the scene that plays, and only there.
func TestSaveWithFeet(t *testing.T) {
	context, ok := context.Background(), check(t)
	rig := song(t)
	save := func() *proto.Preset {
		ok(rig.Save(context, &proto.SaveRequest{Place: 0, Name: "Song"}))
		return rig.presets[0]
	}
	stomp(rig, 0)
	rig.obey(message(controlChange, 108, 127))
	if saved := save(); saved.Chain[0].Values[0] != 0 || len(saved.Knobs) != 0 {
		t.Errorf("a boost of the scene before is saved: %v, %v", saved.Chain[0], saved.Knobs)
	}
	stomp(rig, 0)
	if saved := save(); saved.Chain[0].Values[0] != 0 || len(saved.Knobs) != 1 {
		t.Errorf("a boost of the second scene is in the first: %v, %v", saved.Chain[0], saved.Knobs)
	}
	ok(rig.Load(context, &proto.PresetRequest{Place: 0}))
	expect(t, rig, "the first scene after a load", 0, "|||")
	rig.obey(message(controlChange, 108, 127))
	expect(t, rig, "the second scene after a load", 6, "|.|")
	rig.obey(message(controlChange, 108, 127))
	expect(t, rig, "the third scene after a load", 0, "|||")

	// a copy of the scene that plays is as it is heard, the scene itself is as edited
	rig = song(t)
	stomp(rig, 0)
	ok(rig.SetScenes(context, &proto.SetScenesRequest{Scenes: []*proto.SceneFrom{{From: 0}, {From: 1}, {From: 0}}}))
	expect(t, rig, "after the copy", 6, "|.|")
	for scene, want := range []float32{0, 0, 6} {
		ok(rig.Do(context, target(proto.Target_CHOOSE_SCENE, scene)))
		if value := rig.chain.Slot(1).Get(0); value != want {
			t.Errorf("scene %d has the level %v, want %v", scene, value, want)
		}
	}
	// a new name alone changes nothing
	rig = song(t)
	stomp(rig, 0)
	ok(rig.SetScenes(context, &proto.SetScenesRequest{Scenes: []*proto.SceneFrom{{From: 0, Name: "Verse"}, {From: 1}}}))
	if knobs := rig.state.Get().Stage.Knobs; len(knobs) != 0 {
		t.Errorf("after a new name the knobs %v differ", knobs)
	}
}

// A preset that is saved at once has the knob where the expression pedal is, in all
// scenes, and the app sees it there.
func TestSaveWithPedal(t *testing.T) {
	context, ok := context.Background(), check(t)
	rig := song(t)
	bind(t, rig, false, &proto.Binding{Slot: target(proto.Target_EXPRESSION, 0), Targets: []*proto.Target{toKnob(1, -12, 12)}})
	rig.obey(message(controlChange, 11, 0))
	rig.obey(message(controlChange, 11, 127))
	ok(rig.Save(context, &proto.SaveRequest{Place: 0, Name: "Song"}))
	if saved := rig.presets[0]; saved.Chain[0].Values[0] != 12 || len(saved.Knobs) != 0 {
		t.Errorf("saved %v, %v", saved.Chain[0], saved.Knobs)
	}
	if value := rig.state.Get().Chain[0].Values[0]; value != 12 {
		t.Errorf("the app sees %v", value)
	}
	rig.obey(message(controlChange, 108, 127))
	expect(t, rig, "the pedal in the next scene", 12, "|||")
}

// A switch that is held while another preset comes leaves that one alone.
func TestHeldOverPreset(t *testing.T) {
	context, ok := context.Background(), check(t)
	rig, _, pedal := open(t, t.TempDir())
	presets(t, rig, 0, 1)
	ok(rig.Do(context, target(proto.Target_SET_MODE, int(proto.Mode_STOMP))))
	bind(t, rig, false, &proto.Binding{Slot: target(proto.Target_SWITCH, 0), Momentary: true, Targets: []*proto.Target{
		toBlock(3, 0, 1), toKnob(1, -20, 6), target(proto.Target_TUNER, 0), target(proto.Target_CHOOSE_SCENE, 2)}})
	ok(rig.Save(context, &proto.SaveRequest{Place: 0, Name: "Swell"}))
	rig.obey(message(controlChange, 80, 127))
	if scene := rig.state.Get().Stage.Scene; scene != 2 || !pedal.tuning {
		t.Errorf("held: scene %d, tuner %v", scene, pedal.tuning)
	}
	expect(t, rig, "held", 6, "||||") // though the scene comes last in the list
	rig.obey(message(controlChange, 105, 127))
	rig.obey(message(controlChange, 108, 127))
	rig.obey(message(controlChange, 80, 0))
	expect(t, rig, "let go in the next preset", 0, "||||")
	if state := rig.state.Get(); state.Preset != 1 || state.Stage.Scene != 1 || pedal.tuning {
		t.Errorf("let go: preset %d, scene %d, tuner %v", state.Preset, state.Stage.Scene, pedal.tuning)
	}

	// a press that waits for the foot to go, too
	ok(rig.Configure(context, &proto.Controls{Hold: true}))
	rig.obey(message(controlChange, 81, 127))
	ok(rig.Load(context, &proto.PresetRequest{Place: 1}))
	rig.obey(message(controlChange, 81, 0))
	expect(t, rig, "a press of the preset before", 0, "|||.")

	// a switch may do something and load the next preset, which has other blocks
	ok(rig.Configure(context, &proto.Controls{}))
	bind(t, rig, false, &proto.Binding{Slot: target(proto.Target_SWITCH, 1), Targets: []*proto.Target{target(proto.Target_NEXT_PRESET, 0), toKnob(1, 0, 9)}})
	stomp(rig, 1)
	expect(t, rig, "after a switch that also loads", 0, "|||.")
}

// A switch that is held while another scene comes does not say how that one is.
func TestHeldOverScene(t *testing.T) {
	context, ok := context.Background(), check(t)
	rig := song(t)
	ok(rig.Do(context, target(proto.Target_CHOOSE_SCENE, 1)))
	ok(rig.Switch(context, &proto.SwitchRequest{Id: 3}))
	ok(rig.Set(context, &proto.SetRequest{Id: 1, Value: 3, Reach: proto.Reach_ACTIVE}))
	ok(rig.Do(context, target(proto.Target_CHOOSE_SCENE, 0)))
	bind(t, rig, false, &proto.Binding{Slot: target(proto.Target_SWITCH, 1), Momentary: true, Targets: []*proto.Target{toKnob(1, -9, 9), toBlock(3, 1, 0)}})
	rig.obey(message(controlChange, 81, 127))
	expect(t, rig, "held", 9, "||.")
	rig.obey(message(controlChange, 81, 0))
	expect(t, rig, "let go", -9, "|||")
	rig.obey(message(controlChange, 81, 127))
	rig.obey(message(controlChange, 108, 127))
	expect(t, rig, "held in the next scene", 3, "||.")
	rig.obey(message(controlChange, 81, 0))
	expect(t, rig, "let go in the next scene", 3, "||.")

	// one that is held for a scene goes back to all that the scene before was
	bind(t, rig, false, &proto.Binding{Slot: target(proto.Target_SWITCH, 2), Momentary: true, Targets: []*proto.Target{toKnob(1, -9, 9), target(proto.Target_CHOOSE_SCENE, 2)}})
	rig.obey(message(controlChange, 82, 127))
	expect(t, rig, "held for a scene", 9, "|||")
	rig.obey(message(controlChange, 82, 0))
	expect(t, rig, "back from the scene", 3, "||.")
	// unless somebody chose another one meanwhile
	rig.obey(message(controlChange, 82, 127))
	ok(rig.Do(context, target(proto.Target_CHOOSE_SCENE, 0)))
	rig.obey(message(controlChange, 82, 0))
	if scene := rig.state.Get().Stage.Scene; scene != 0 {
		t.Errorf("let go after another scene was chosen: scene %d", scene)
	}
}

// The volume stays where a foot left it as long as something can move it, and for a while
// when its controller goes away.
func TestVolumeStays(t *testing.T) {
	context, ok := context.Background(), check(t)
	rig := song(t)
	want := func(what string, wanted float32) {
		t.Helper()
		if value := volume(rig); value < wanted-0.01 || value > wanted+0.01 {
			t.Errorf("%s: the volume is %v, want %v", what, value, wanted)
		}
	}
	quiet := &proto.Binding{Slot: target(proto.Target_SWITCH, 1), Targets: []*proto.Target{{Action: proto.Target_VOLUME, From: 1, To: 0.4}}}
	bind(t, rig, true, quiet)
	stomp(rig, 1)
	want("a switch", 0.4)
	rig.obey(arrival{source: "another", left: true})
	want("another controller left", 0.4)
	bind(t, rig, false, &proto.Binding{Slot: target(proto.Target_SWITCH, 2), Targets: []*proto.Target{toBlock(2, 0, 1)}})
	ok(rig.Configure(context, &proto.Controls{Switches: 6}))
	want("another switch was bound", 0.4)
	presets(t, rig, 0)
	want("another preset, with the switch that holds everywhere", 0.4)
	bind(t, rig, true, &proto.Binding{Slot: quiet.Slot})
	want("nothing moves it any more", 1)

	leave := func() arrival {
		rig.Present(&proto.Controller{Id: "cable", Connected: false})
		settle(rig)
		return arrival{source: "cable", at: rig.missed, missed: true}
	}
	low := func() {
		rig.obey(message(controlChange, 7, 60))
		rig.obey(message(controlChange, 7, 20))
		want("a pedal", 0.14)
	}
	low()
	later := leave()
	want("its link drops", 0.14)
	rig.obey(message(controlChange, 109, 127)) // from another one, whatever happens meanwhile
	want("a scene while it is away", 0.14)
	rig.Present(&proto.Controller{Id: "cable", Connected: true})
	rig.obey(later)
	want("it came back", 0.14)
	rig.obey(message(controlChange, 7, 20))
	want("it is where it was", 0.14)
	rig.obey(message(controlChange, 7, 80))
	want("it moves again", 0.64)
	low()
	first := leave()
	rig.Present(&proto.Controller{Id: "cable", Connected: true})
	second := leave()
	rig.obey(first)
	want("it left again a moment ago", 0.14)
	rig.obey(second)
	want("it does not come back", 1)
	low()
	bind(t, rig, false, &proto.Binding{Slot: target(proto.Target_EXPRESSION, 1), Targets: []*proto.Target{toKnob(1, 0, 6)}})
	want("the pedal moves something else now", 1)
}

// A pedal on a number that nobody knows may look like a switch at first. What that did is
// undone, and it does not happen again.
func TestUnknownPedal(t *testing.T) {
	for _, number := range []byte{0, 1, 12, 16, 50} {
		for _, bypassed := range []bool{false, true} {
			rig, _, pedal := board(t, "level")
			pedal.bypassed = bypassed
			move := func(values ...byte) {
				for _, value := range values {
					rig.obey(message(controlChange, number, value))
				}
			}
			if move(127, 126, 120, 100, 60, 20, 0, 0, 30, 90, 127, 127, 64); pedal.bypassed != bypassed {
				t.Errorf("%d: the bypass was %v, and is %v after the pedal moved", number, bypassed, pedal.bypassed)
			}
			if value := volume(rig); value < 0.49 || value > 0.51 {
				t.Errorf("%d: the volume is %v", number, value)
			}
			switched := pedal.switched
			rig.obey(arrival{source: "cable", left: true})
			if move(127, 126, 120, 100); pedal.switched != switched {
				t.Errorf("%d: it switches the bypass again after the controller came back", number)
			}
		}
	}
	// a switch of the table that turns out to be a pedal is not held for ever
	rig, _, _ := board(t, "overdrive")
	check(t)(rig.Do(context.Background(), target(proto.Target_SET_MODE, int(proto.Mode_STOMP))))
	bind(t, rig, false, &proto.Binding{Slot: target(proto.Target_SWITCH, 0), Momentary: true, Targets: []*proto.Target{toBlock(1, 1, 0)}})
	for _, value := range []byte{127, 120, 100} {
		rig.obey(message(controlChange, 20, value))
	}
	if rig.stands() != "|" || len(rig.pressed) != 0 {
		t.Errorf("the pedal holds a switch: %s", rig.stands())
	}
}

// A switch can be learned beside a pedal that is never quite at rest, and such a pedal too.
func TestLessonBesidePedal(t *testing.T) {
	type sent struct {
		after  time.Duration
		number uint32
		value  uint32
	}
	press := func(after time.Duration) []sent {
		return []sent{{after, 50, 127}, {after + 100*time.Millisecond, 50, 0}}
	}
	jitter := func(number uint32, every time.Duration, values ...uint32) (all []sent) {
		for i := range int(10 * time.Second / every) {
			all = append(all, sent{time.Duration(i) * every, number, values[i%len(values)]})
		}
		return all
	}
	heel := []sent{}
	for i := range uint32(128) {
		heel = append(heel, sent{time.Second + time.Duration(i)*8*time.Millisecond, 11, 127 - i}, sent{4*time.Second + time.Duration(i)*8*time.Millisecond, 11, i})
	}
	fine := []sent{}
	for _, one := range heel {
		fine = append(fine, one, sent{one.after + time.Millisecond, 43, one.value * 37 % 128})
	}
	for name, test := range map[string]struct {
		all      []sent
		number   uint32
		press    proto.Control_Press
		triggers int
	}{
		"half way":               {append(jitter(11, 400*time.Millisecond, 64, 65), press(3*time.Second+50*time.Millisecond)...), 50, proto.Control_HOLDS, 1},
		"often":                  {append(jitter(11, 7*time.Millisecond, 64, 66, 65, 63, 62), press(3*time.Second)...), 50, proto.Control_HOLDS, 1},
		"seldom":                 {append(jitter(11, 1700*time.Millisecond, 64, 65), press(4*time.Second)...), 50, proto.Control_HOLDS, 1},
		"at the toe":             {append(jitter(11, 400*time.Millisecond, 127, 126), press(3*time.Second+50*time.Millisecond)...), 50, proto.Control_HOLDS, 1},
		"at the heel":            {append(jitter(11, 400*time.Millisecond, 0, 1), press(3*time.Second+50*time.Millisecond)...), 50, proto.Control_HOLDS, 1},
		"touched before":         {append(slices.Clone(heel[:128]), press(3*time.Second)...), 50, proto.Control_HOLDS, 1},
		"a switch with a number": {append(jitter(11, 400*time.Millisecond, 64, 65), sent{3*time.Second + 50*time.Millisecond, 50, 5}, sent{5*time.Second + 50*time.Millisecond, 50, 5}), 50, proto.Control_REPEATS, 1},
		"the pedal itself":       {append(append(jitter(11, 300*time.Millisecond, 64, 65)[:3], heel...), jitter(11, 300*time.Millisecond, 126, 127)[17:]...), 11, proto.Control_MOVES, 1},
		"a fine pedal":           {fine, 11, proto.Control_MOVES, 2},
	} {
		all := slices.Clone(test.all)
		slices.SortStableFunc(all, func(one, other sent) int { return int(one.after - other.after) })
		lesson, start, over := &lesson{}, time.Now(), time.Duration(0)
		for _, one := range append(all, sent{after: time.Hour}) {
			if over > 0 && one.after > over+silence {
				lesson.settle()
				over = 0
			}
			if lesson.step == proto.Learning_DONE {
				break
			}
			if lesson.hear(heard{"cable", trigger{proto.Trigger_CONTROL_CHANGE, 1, one.number, one.value}, start.Add(one.after)}) {
				over = max(one.after, 1)
			}
		}
		if got := lesson.control; lesson.step != proto.Learning_DONE || got.Press != test.press || got.Triggers[0].Number != test.number || len(got.Triggers) != test.triggers {
			t.Errorf("%s: %v, %v", name, lesson.step, got)
		}
		if test.press == proto.Control_MOVES && lesson.control.GetReleased() > 1 {
			t.Errorf("%s: the ends are %v", name, lesson.control)
		}
	}
}

// The same with the clock of the pedal, as the app sees it.
func TestLearnBesidePedal(t *testing.T) {
	rig, _, _ := board(t, "level")
	limited, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	go func() {
		for i := range 1000 {
			rig.Receive("cable", midi.Message{Status: controlChange, Data: [2]byte{11, byte(64 + i%2)}})
			if i == 25 || i == 28 {
				rig.Receive("cable", midi.Message{Status: controlChange, Data: [2]byte{50, byte((28 - i) * 42)}})
			}
			time.Sleep(20 * time.Millisecond)
			if limited.Err() != nil {
				return
			}
		}
	}()
	var last *proto.Learning
	if err := rig.learn(limited, func(learning *proto.Learning) error { last = learning; return nil }, 300*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if last.Step != proto.Learning_DONE || last.Control.Triggers[0].Number != 50 || last.Last.Number != 50 {
		t.Errorf("learned %v", last)
	}
	stop()
}

// The echoes of a scene ring on as they were in the next one, where their block is off and
// its knobs are others.
func TestSceneEchoes(t *testing.T) {
	context, ok := context.Background(), check(t)
	echoes := func(others bool) (out []int32) {
		rig, engine, _ := board(t, "delay")
		ok(rig.SetScenes(context, &proto.SetScenesRequest{Scenes: []*proto.SceneFrom{{}, {}}}))
		set := func(name string, value float32) {
			ok(rig.Set(context, &proto.SetRequest{Id: 1, Param: knobOf(rig, 1, name), Value: value, Reach: proto.Reach_ACTIVE}))
		}
		set("mix", 80)
		set("time", 600)
		set("feedback", 60)
		ok(rig.Do(context, target(proto.Target_CHOOSE_SCENE, 1)))
		ok(rig.Switch(context, &proto.SwitchRequest{Id: 1}))
		if !others {
			set("mix", 80)
			set("time", 600)
			set("feedback", 60)
		}
		ok(rig.Do(context, target(proto.Target_CHOOSE_SCENE, 0)))
		play := func(seconds int, amplitude float64) (out []int32) {
			for block := range seconds * effect.Rate / effect.Frames {
				frames := make([]int32, 2*effect.Frames)
				for i := range effect.Frames {
					frames[2*i] = int32(amplitude * math.Sin(2*math.Pi*440*float64(block*effect.Frames+i)/effect.Rate) * (1 << 31))
				}
				engine.Run(frames, func([]float32) {})
				out = append(out, frames...)
			}
			return out
		}
		play(2, 0.1)
		rig.obey(message(controlChange, 108, 127))
		return play(2, 0)
	}
	same, others := echoes(false), echoes(true)
	if !slices.Equal(same, others) {
		t.Error("the echoes follow the knobs of the next scene")
	}
	if loudest := slices.Max(same[len(same)/2:]); loudest < 1<<31/100 {
		t.Errorf("after a second the echoes are at %v", float64(loudest)/(1<<31))
	}
}
