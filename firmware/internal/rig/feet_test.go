package rig

import (
	"context"
	"fmt"
	"io/fs"
	"math"
	"math/rand/v2"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
	"github.com/jeonghyeon-net/stompi/firmware/internal/midi"
	protobuf "google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

const (
	controlChange = 0xb0
	programChange = 0xc0
	noteOn        = 0x90
)

var (
	began    = time.Now()
	messages atomic.Int64 // until now, of all tests, some of which run at once
)

// message is one that comes over the cable, a second after the one before.
func message(status byte, data ...byte) arrival {
	at := began.Add(time.Duration(messages.Add(1)) * time.Second)
	arrival := arrival{source: "cable", message: midi.Message{Status: status}, at: at}
	copy(arrival.message.Data[:], data)
	return arrival
}

// board is a rig with some blocks, whose ids count from 1.
func board(t testing.TB, kinds ...string) (*Rig, *effect.Engine, *pedal) {
	rig, engine, pedal := open(t, t.TempDir())
	for i, kind := range kinds {
		if _, err := rig.Add(context.Background(), &proto.AddRequest{Kind: kind, Place: uint32(i)}); err != nil {
			t.Fatal(err)
		}
	}
	return rig, engine, pedal
}

func (r *Rig) stands() string {
	var on strings.Builder
	for _, block := range r.state.Get().Chain {
		if block.On {
			on.WriteString("|")
		} else {
			on.WriteString(".")
		}
	}
	return on.String()
}

func target(action proto.Target_Action, number int) *proto.Target {
	return &proto.Target{Action: action, Number: uint32(number)}
}

// A scene has its own blocks on, and its own values of the knobs that differ.
func TestScenes(t *testing.T) {
	context, ok := context.Background(), check(t)
	folder := t.TempDir()
	rig, _, _ := open(t, folder)
	for range 3 {
		ok(rig.Add(context, &proto.AddRequest{Kind: "level", Place: 9}))
	}
	knob := func(id uint32) float32 { return rig.chain.Slot(id).Get(0) }
	set := func(id uint32, value float32, reach proto.Reach) {
		t.Helper()
		ok(rig.Set(context, &proto.SetRequest{Id: id, Value: value, Reach: reach}))
	}
	scene := func(number int) {
		t.Helper()
		ok(rig.Do(context, target(proto.Target_CHOOSE_SCENE, number)))
		rig.sync(func(*proto.RigState) {})
	}
	set(1, 1, proto.Reach_ACTIVE) // with one scene there is nothing to differ from
	ok(rig.SetScenes(context, &proto.SetScenesRequest{Scenes: []*proto.SceneFrom{{Name: "Verse"}, {Name: "Chorus"}, {}}}))
	if stage := rig.state.Get().Stage; !slices.Equal(stage.Scenes, []string{"Verse", "Chorus", "Scene 3"}) || stage.Scene != 0 || len(stage.Knobs) != 0 {
		t.Fatalf("the scenes are %v", stage)
	}
	scene(1)
	ok(rig.Switch(context, &proto.SwitchRequest{Id: 1}))                         // only here
	ok(rig.Switch(context, &proto.SwitchRequest{Id: 3, Reach: proto.Reach_ALL})) // everywhere
	set(1, 2, proto.Reach_AUTO)                                                  // everywhere
	set(2, 5, proto.Reach_ACTIVE)                                                // only here
	set(2, 6, proto.Reach_AUTO)                                                  // as it differs already
	if scene(0); rig.stands() != "||." || knob(1) != 2 || knob(2) != 0 {
		t.Errorf("the first scene: %s, %v, %v", rig.stands(), knob(1), knob(2))
	}
	if scene(1); rig.stands() != ".|." || knob(1) != 2 || knob(2) != 6 {
		t.Errorf("the second scene: %s, %v, %v", rig.stands(), knob(1), knob(2))
	}
	if knobs := rig.state.Get().Stage.Knobs; len(knobs) != 1 || knobs[0].Block != 2 {
		t.Errorf("the knobs that differ: %v", knobs)
	}

	// a block that comes back after it was removed is as it was in every scene
	ok(rig.Remove(context, &proto.BlockRequest{Id: 2}))
	ok(rig.Add(context, &proto.AddRequest{Kind: "level", Place: 1, Id: 2}))
	set(2, 6, proto.Reach_AUTO)
	if scene(0); knob(2) != 0 {
		t.Errorf("after its removal was undone, the first scene has %v", knob(2))
	}
	// another file makes another block, which is the same for the player
	ok(rig.Choose(context, &proto.ChooseRequest{Id: 1}))
	id := rig.state.Get().Chain[0].Id
	if scene(1); id == 1 || rig.stands() != ".|." {
		t.Errorf("after another file: block %d, %s", id, rig.stands())
	}

	// the chorus first, then a copy of it, without the third; the one that plays goes on
	ok(rig.SetScenes(context, &proto.SetScenesRequest{Scenes: []*proto.SceneFrom{{From: 1, Name: "Chorus"}, {From: 0, Name: "Verse"}, {From: 1, Name: "Solo"}}}))
	if stage := rig.state.Get().Stage; stage.Scene != 0 || !slices.Equal(stage.Scenes, []string{"Chorus", "Verse", "Solo"}) {
		t.Errorf("moved: %v", stage)
	}
	if scene(2); rig.stands() != ".|." || knob(2) != 6 {
		t.Errorf("the copy: %s, %v", rig.stands(), knob(2))
	}
	scene(1)
	ok(rig.Save(context, &proto.SaveRequest{Place: 5, Name: "Song"}))
	saved := rig.presets[5]
	if !(!saved.Chain[0].On && saved.Chain[1].Values[0] == 6) {
		t.Errorf("an older pedal would play %v", saved.Chain)
	}
	rig.later.Write()
	rig, _, _ = open(t, folder)
	if stage := rig.state.Get().Stage; stage.Scene != 0 || len(stage.Scenes) != 3 || rig.stands() != ".|." || knob(2) != 6 {
		t.Errorf("after a start: %v, %s, %v", stage, rig.stands(), knob(2))
	}
	if scene(1); rig.stands() != "||." || knob(2) != 0 {
		t.Errorf("after a start, the verse: %s, %v", rig.stands(), knob(2))
	}
	// without the scene that plays, the next one does
	ok(rig.SetScenes(context, &proto.SetScenesRequest{Scenes: []*proto.SceneFrom{{From: 0, Name: "Chorus"}}}))
	if stage := rig.state.Get().Stage; stage.Scene != 0 || len(stage.Knobs) != 0 || rig.stands() != ".|." {
		t.Errorf("with one scene: %v, %s", stage, rig.stands())
	}
	for _, wrong := range [][]*proto.SceneFrom{nil, {{From: 7}}, make([]*proto.SceneFrom, 9)} {
		if _, err := rig.SetScenes(context, &proto.SetScenesRequest{Scenes: wrong}); err == nil {
			t.Errorf("took %d scenes", len(wrong))
		}
	}
}

// A preset of before has one scene, and what an older pedal changed counts.
func TestScenesOfOldPresets(t *testing.T) {
	rig, _, _ := open(t, t.TempDir())
	old := &proto.Preset{Name: "Old", Chain: []*proto.Block{{Id: 4, Kind: "level", On: true, Values: []float32{3}}, {Id: 9, Kind: "level", Values: []float32{0}}}}
	mended := protobuf.CloneOf(old)
	mended.Scenes = []*proto.Scene{{Name: "One", Off: []uint32{4}, Values: []float32{8, 9}}, {Name: "Two", Off: []uint32{4}, Values: []float32{8, 9}}}
	mended.Knobs = []*proto.Knob{{Block: 77}, {Block: 4}}
	if err := rig.put(map[int]*proto.Preset{0: old, 1: mended}); err != nil {
		t.Fatal(err)
	}
	rig.obey(message(programChange, 0))
	if stage := rig.state.Get().Stage; !slices.Equal(stage.Scenes, []string{"Scene 1"}) || rig.stands() != "|." {
		t.Errorf("an old preset: %v, %s", stage, rig.stands())
	}
	rig.obey(message(programChange, 1))
	if value := rig.chain.Slot(4).Get(0); rig.stands() != "|." || value != 3 {
		t.Errorf("the chain says %s, %v", rig.stands(), value)
	}
	rig.obey(message(controlChange, 108, 127))
	if value := rig.chain.Slot(4).Get(0); rig.stands() != ".|" || value != 9 {
		t.Errorf("the second scene is %s, %v", rig.stands(), value)
	}
}

// counting counts what is read from the card.
type counting struct {
	card
	reads *atomic.Int32
}

func (c counting) Open(name string) (fs.File, error) {
	c.reads.Add(1)
	return c.card.Open(name)
}

// Changing the scene makes no gap and no click, loads nothing, and keeps the blocks.
func TestSceneSound(t *testing.T) {
	context, ok := context.Background(), check(t)
	rig, engine, _ := board(t, "level", "delay", "level", "plate")
	reads := counting{cardIn(t.TempDir(), 0), new(atomic.Int32)}
	if err := rig.ChangeCard(func(use func(Card)) error { use(reads); return nil }); err != nil {
		t.Fatal(err)
	}
	ok(rig.SetScenes(context, &proto.SetScenesRequest{Scenes: []*proto.SceneFrom{{}, {}}}))
	ok(rig.Do(context, target(proto.Target_CHOOSE_SCENE, 1)))
	ok(rig.Switch(context, &proto.SwitchRequest{Id: 2}))
	ok(rig.Switch(context, &proto.SwitchRequest{Id: 4}))
	ok(rig.Set(context, &proto.SetRequest{Id: 1, Value: -9, Reach: proto.Reach_ACTIVE}))
	slots := slices.Clone(rig.chain.Slots)
	reads.reads.Store(0)
	phase, last, most, quietest := 0.0, 0.0, 0.0, 1.0
	frames := make([]int32, 2*effect.Frames)
	for block := range 3000 {
		if block%300 == 299 {
			rig.obey(message(controlChange, 108, 127))
		}
		for i := range effect.Frames {
			frames[2*i] = int32(0.2 * math.Sin(phase) * (1 << 31))
			phase += 2 * math.Pi * 440 / effect.Rate
		}
		engine.Run(frames, func([]float32) {})
		loud := 0.0
		for i := range effect.Frames {
			now := float64(frames[2*i]) / (1 << 31)
			most, last, loud = max(most, math.Abs(now-last)), now, max(loud, math.Abs(now))
		}
		if block > 10 {
			quietest = min(quietest, loud)
		}
	}
	// with the echoes at most three such sines at once
	if most > 0.05 || quietest < 0.001 {
		t.Errorf("a jump of %.3f, and down to %.4f", most, quietest)
	}
	if !slices.Equal(slots, rig.chain.Slots) || reads.reads.Load() != 0 {
		t.Errorf("the scenes made new blocks, or read %d files", reads.reads.Load())
	}
}

// presets fills places, each with a level block, and loads the first.
func presets(t testing.TB, rig *Rig, filled ...int) {
	all := map[int]*proto.Preset{}
	for _, place := range filled {
		all[place] = &proto.Preset{Name: fmt.Sprintf("Preset %d", place), Chain: []*proto.Block{
			{Id: 1, Kind: "level", On: true, Values: []float32{0}}, {Id: 2, Kind: "overdrive", On: true}, {Id: 3, Kind: "clean", On: true}, {Id: 4, Kind: "delay"}},
			Scenes: []*proto.Scene{{Name: "Verse"}, {Name: "Chorus"}, {Name: "Solo"}}}
	}
	if err := rig.put(all); err != nil {
		t.Fatal(err)
	}
	rig.mu.Lock()
	defer rig.mu.Unlock()
	rig.publish()
	if err := rig.load(filled[0]); err != nil {
		t.Fatal(err)
	}
}

// Without any set-up, the messages of usual controllers do what one expects.
func TestUsualMessages(t *testing.T) {
	rig, _, pedal := open(t, t.TempDir())
	presets(t, rig, 0, 1, 2, 3, 5, 9)
	now := func() string {
		state := rig.state.Get()
		return fmt.Sprintf("%v bank %d preset %d scene %d %s", state.Stage.Mode, state.Stage.Bank, state.Preset, state.Stage.Scene, rig.stands())
	}
	for i, step := range []struct {
		message arrival
		want    string
	}{
		{message(programChange, 2), "PRESET bank 0 preset 2 scene 0 |||."},
		{message(controlChange, 103, 127), "PRESET bank 1 preset 2 scene 0 |||."}, // the switches have others, and nothing is loaded
		{message(controlChange, 103, 0), "PRESET bank 1 preset 2 scene 0 |||."},
		{message(controlChange, 81, 127), "PRESET bank 1 preset 5 scene 0 |||."},
		{message(controlChange, 81, 0), "PRESET bank 1 preset 5 scene 0 |||."},
		{message(controlChange, 80, 127), "PRESET bank 1 preset 5 scene 0 |||."}, // an empty place
		{message(controlChange, 80, 0), "PRESET bank 1 preset 5 scene 0 |||."},
		{message(controlChange, 104, 1), "PRESET bank 0 preset 5 scene 0 |||."},
		{message(controlChange, 104, 1), "PRESET bank 2 preset 5 scene 0 |||."}, // round the end
		{message(controlChange, 102, 2), "PRESET bank 1 preset 5 scene 0 |||."},
		{message(controlChange, 105, 127), "PRESET bank 2 preset 9 scene 0 |||."},
		{message(controlChange, 105, 127), "PRESET bank 0 preset 0 scene 0 |||."},
		{message(controlChange, 106, 127), "PRESET bank 2 preset 9 scene 0 |||."},
		{message(controlChange, 18, 127), "PRESET bank 2 preset 9 scene 0 |||."}, // empty again
		{message(controlChange, 17, 127), "PRESET bank 2 preset 9 scene 0 |||."},
		{message(controlChange, 85, 2), "STOMP bank 2 preset 9 scene 0 |||."},
		{message(programChange, 0), "STOMP bank 2 preset 9 scene 0 |.|."}, // the first block that one steps on
		{message(programChange, 5), "STOMP bank 2 preset 9 scene 0 |.||"}, // the fifth program is the second switch
		{message(controlChange, 17, 0), "STOMP bank 2 preset 9 scene 0 |.||"},
		{message(controlChange, 17, 127), "STOMP bank 2 preset 9 scene 0 ||||"},
		{message(controlChange, 17, 127), "STOMP bank 2 preset 9 scene 0 ||||"},
		{message(controlChange, 21, 127), "STOMP bank 2 preset 9 scene 0 |||."},
		{message(controlChange, 21, 0), "STOMP bank 2 preset 9 scene 0 |||."},
		{message(controlChange, 85, 127), "SCENE bank 2 preset 9 scene 0 |||."},
		{message(controlChange, 85, 0), "SCENE bank 2 preset 9 scene 0 |||."},
		{message(controlChange, 66, 127), "SCENE bank 2 preset 9 scene 2 ||||"},
		{message(controlChange, 66, 127), "SCENE bank 2 preset 9 scene 2 ||||"}, // still there
		{message(controlChange, 107, 2), "SCENE bank 2 preset 9 scene 1 ||||"},
		{message(controlChange, 107, 2), "SCENE bank 2 preset 9 scene 1 ||||"},
		{message(controlChange, 107, 127), "SCENE bank 2 preset 9 scene 0 |||."},
		{message(controlChange, 109, 9), "SCENE bank 2 preset 9 scene 2 ||||"},
		{message(controlChange, 108, 9), "SCENE bank 2 preset 9 scene 0 |||."},
		{message(controlChange, 3, 5), "SCENE bank 2 preset 9 scene 1 ||||"},
		{message(controlChange, 2, 5), "SCENE bank 2 preset 9 scene 0 |||."},
		{message(controlChange, 25, 0), "SCENE bank 2 preset 9 scene 1 ||||"}, // sent with 0 at every press
		{message(controlChange, 25, 0), "SCENE bank 2 preset 9 scene 2 ||||"},
		{message(controlChange, 24, 127), "SCENE bank 2 preset 9 scene 1 ||||"},
		{message(controlChange, 24, 0), "SCENE bank 2 preset 9 scene 1 ||||"},
		{message(controlChange, 110, 127), "SCENE bank 2 preset 9 scene 1 ||||"},
		{message(controlChange, 118, 127), "SCENE bank 2 preset 9 scene 1 ||||"},
		{message(controlChange, 85, 1), "PRESET bank 2 preset 9 scene 1 ||||"},
	} {
		if rig.obey(step.message); now() != step.want {
			t.Fatalf("%d: after %v: %s, want %s", i, step.message.message, now(), step.want)
		}
	}
	if pedal.switched != 0 {
		t.Errorf("the bypass was switched %d times", pedal.switched)
	}
	rig.obey(message(controlChange, 50, 127))
	rig.obey(message(controlChange, 50, 0))
	if !pedal.bypassed || pedal.switched != 1 {
		t.Error("a switch that nothing is known of does not switch the bypass")
	}
	if rig.obey(message(noteOn, 60, 90)); pedal.bypassed {
		t.Error("a note does not switch the bypass")
	}
	if rig.obey(message(controlChange, 86, 1)); !pedal.tuning || !rig.state.Get().Stage.Tuner {
		t.Error("no tuner")
	}
	if rig.obey(message(controlChange, 86, 1)); pedal.tuning {
		t.Error("the tuner stays")
	}
	first := message(controlChange, 64, 127)
	rig.obey(first)
	first.at = first.at.Add(500 * time.Millisecond)
	if rig.obey(first); rig.state.Get().Tempo != 120 {
		t.Errorf("taps every half a second make %v", rig.state.Get().Tempo)
	}
}

// The four modes of a small controller with four switches, as it sends them.
func TestSmallController(t *testing.T) {
	for name, all := range map[string][]arrival{
		"program changes": {message(programChange, 1)},
		"momentary":       {message(controlChange, 21, 127), message(controlChange, 21, 0)},
	} {
		rig, _, _ := open(t, t.TempDir())
		presets(t, rig, 0, 1)
		for _, one := range all {
			rig.obey(one)
		}
		if place := rig.state.Get().Preset; place != 1 {
			t.Errorf("%s: preset %d", name, place)
		}
	}
	// a switch that always sends 0, and one that sends another value than the one beside it
	rig, _, _ := open(t, t.TempDir())
	presets(t, rig, 0, 1, 2)
	check(t)(rig.Configure(context.Background(), &proto.Controls{Controls: []*proto.Control{
		{Triggers: []*proto.Trigger{{Number: 1}}, Target: target(proto.Target_SWITCH, 1), Press: proto.Control_REPEATS},
		{Triggers: []*proto.Trigger{{Number: 1, Value: 7}}, Target: target(proto.Target_SWITCH, 2), Press: proto.Control_REPEATS, Pressed: 7},
	}}))
	for _, step := range []struct{ value, want int32 }{{0, 1}, {7, 2}, {3, 2}, {0, 1}} {
		if rig.obey(message(controlChange, 1, byte(step.value))); rig.state.Get().Preset != step.want {
			t.Errorf("the value %d leads to preset %d", step.value, rig.state.Get().Preset)
		}
	}
}

func bind(t testing.TB, rig *Rig, everywhere bool, binding *proto.Binding) {
	t.Helper()
	if _, err := rig.Bind(context.Background(), &proto.BindRequest{Binding: binding, Everywhere: everywhere}); err != nil {
		t.Fatal(err)
	}
}

// A switch moves several targets at once, stays or springs back, and its light tells how
// things are.
func TestBindings(t *testing.T) {
	context, ok := context.Background(), check(t)
	rig, _, pedal := board(t, "overdrive", "delay", "level")
	ok(rig.Do(context, target(proto.Target_SET_MODE, int(proto.Mode_STOMP))))
	light := func(number int) bool { return rig.state.Get().Stage.Switches[number].On }
	bind(t, rig, false, &proto.Binding{Slot: target(proto.Target_SWITCH, 0), Name: "Solo", Targets: []*proto.Target{
		{Action: proto.Target_KNOB, Block: 3, From: 0, To: 6}, {Action: proto.Target_BLOCK, Block: 2, From: 1}, target(proto.Target_TUNER, 1)}})
	bind(t, rig, false, &proto.Binding{Slot: target(proto.Target_SWITCH, 1), Momentary: true, Targets: []*proto.Target{{Action: proto.Target_BLOCK, Block: 1, From: 1}}})
	bind(t, rig, true, &proto.Binding{Slot: target(proto.Target_SWITCH, 3), Targets: []*proto.Target{target(proto.Target_BYPASS, 0)}})
	if name := rig.state.Get().Stage.Switches[0].Name; name != "Solo" || light(0) {
		t.Errorf("the switch is %q, and lit: %v", name, light(0))
	}
	down, up := message(controlChange, 80, 127), message(controlChange, 80, 0)
	rig.obey(down)
	rig.obey(up)
	if value := rig.chain.Slot(3).Get(0); value != 6 || rig.stands() != "|.|" || !light(0) || !pedal.tuning {
		t.Errorf("on: %v, %s, light %v, tuner %v", value, rig.stands(), light(0), pedal.tuning)
	}
	rig.obey(down)
	if value := rig.chain.Slot(3).Get(0); value != 0 || rig.stands() != "|||" || light(0) {
		t.Errorf("off: %v, %s, light %v", value, rig.stands(), light(0))
	}
	ok(rig.Set(context, &proto.SetRequest{Id: 3, Value: 5}))
	rig.sync(func(*proto.RigState) {})
	if !light(0) {
		t.Error("the app turned the knob, but the light is off")
	}
	rig.obey(message(controlChange, 81, 127))
	if rig.stands() != ".||" || !light(1) {
		t.Errorf("held: %s", rig.stands())
	}
	rig.obey(message(controlChange, 81, 0))
	if rig.stands() != "|||" || light(1) {
		t.Errorf("let go: %s", rig.stands())
	}
	if rig.obey(message(controlChange, 83, 127)); !pedal.bypassed || !light(3) {
		t.Error("what holds everywhere does nothing")
	}
	// a preset may say something else, and take it back
	bind(t, rig, false, &proto.Binding{Slot: target(proto.Target_SWITCH, 3), Targets: []*proto.Target{{Action: proto.Target_BLOCK, Block: 1}}})
	if name := rig.state.Get().Stage.Switches[3].Name; name != "Overdrive" {
		t.Errorf("the preset binds it, but it is %q", name)
	}
	bind(t, rig, false, &proto.Binding{Slot: target(proto.Target_SWITCH, 3)})
	if name := rig.state.Get().Stage.Switches[3].Name; name != "Bypass" {
		t.Errorf("not bound any more, it is %q", name)
	}
	rig.obey(message(controlChange, 83, 0))
	for _, wrong := range []*proto.BindRequest{
		{},
		{Binding: &proto.Binding{Slot: target(proto.Target_TAP, 0)}},
		{Binding: &proto.Binding{Slot: target(proto.Target_SWITCH, 10)}},
		{Binding: &proto.Binding{Slot: target(proto.Target_SWITCH, 0), Targets: []*proto.Target{{Action: proto.Target_KNOB, Block: 3, Knob: 99}}}},
		{Binding: &proto.Binding{Slot: target(proto.Target_SWITCH, 0), Targets: []*proto.Target{{Action: proto.Target_KNOB, Block: 99}}}},
		{Binding: &proto.Binding{Slot: target(proto.Target_SWITCH, 0), Targets: []*proto.Target{target(proto.Target_SWITCH, 0)}}},
		{Binding: &proto.Binding{Slot: target(proto.Target_EXPRESSION, 0), Targets: []*proto.Target{target(proto.Target_TAP, 0)}}},
		{Binding: &proto.Binding{Slot: target(proto.Target_EXPRESSION, 0), Curve: float32(math.NaN())}},
		{Binding: &proto.Binding{Slot: target(proto.Target_SWITCH, 0), Targets: []*proto.Target{{Action: proto.Target_BLOCK, Block: 1}}}, Everywhere: true},
	} {
		if _, err := rig.Bind(context, wrong); err == nil {
			t.Errorf("bound %v", wrong)
		}
	}
}

// A switch for a scene goes there and back.
func TestSceneSwitch(t *testing.T) {
	context, ok := context.Background(), check(t)
	rig, _, _ := board(t, "level")
	ok(rig.SetScenes(context, &proto.SetScenesRequest{Scenes: []*proto.SceneFrom{{}, {}, {}}}))
	ok(rig.Do(context, target(proto.Target_SET_MODE, int(proto.Mode_STOMP))))
	bind(t, rig, false, &proto.Binding{Slot: target(proto.Target_SWITCH, 0), Momentary: true, Targets: []*proto.Target{target(proto.Target_CHOOSE_SCENE, 2)}})
	bind(t, rig, false, &proto.Binding{Slot: target(proto.Target_SWITCH, 1), Targets: []*proto.Target{target(proto.Target_CHOOSE_SCENE, 2)}})
	ok(rig.Do(context, target(proto.Target_CHOOSE_SCENE, 1)))
	for _, step := range []struct {
		number, value byte
		want          uint32
	}{{80, 127, 2}, {80, 0, 1}, {81, 127, 2}, {81, 0, 2}, {81, 127, 1}, {81, 0, 1}} {
		if rig.obey(message(controlChange, step.number, step.value)); rig.state.Get().Stage.Scene != step.want {
			t.Errorf("after %v scene %d", step, rig.state.Get().Stage.Scene)
		}
	}
}

func volume(rig *Rig) float32 { return float32frombits(&rig.volume) }

// An expression pedal moves what it is bound to, along its curve, and holds it when a
// scene or a preset comes. Nobody has to set it up.
func TestExpression(t *testing.T) {
	context, ok := context.Background(), check(t)
	rig, _, pedal := board(t, "level", "wah")
	move := func(number byte, values ...byte) {
		for _, value := range values {
			rig.obey(message(controlChange, number, value))
		}
	}
	if move(11, 0); volume(rig) != 1 {
		t.Errorf("a pedal that is plugged in at its heel makes the volume %v", volume(rig))
	}
	if move(11, 64); math.Abs(float64(volume(rig)-0.5)) > 0.01 {
		t.Errorf("half way the volume is %v", volume(rig))
	}
	if move(11, 126); volume(rig) != 1 {
		t.Errorf("nearly at the toe the volume is %v", volume(rig))
	}
	mode, sweep := knobOf(rig, 2, "mode"), knobOf(rig, 2, "pedal")
	ok(rig.Set(context, &proto.SetRequest{Id: 2, Param: mode, Value: 2}))
	wah := rig.chain.Slot(2)
	if move(11, 0, 127); wah.Get(int(sweep)) != 100 || volume(rig) != 1 {
		t.Errorf("the wah is at %v, the volume at %v", wah.Get(int(sweep)), volume(rig))
	}
	// a number that nobody knows is a pedal once it moves as one
	if move(50, 0, 40, 41, 0, 127); wah.Get(int(sweep)) != 100 || pedal.switched != 0 {
		t.Errorf("the wah is at %v, the bypass was switched %d times", wah.Get(int(sweep)), pedal.switched)
	}
	bind(t, rig, false, &proto.Binding{Slot: target(proto.Target_EXPRESSION, 0), Curve: 1, Targets: []*proto.Target{
		{Action: proto.Target_KNOB, Block: 1, From: 12, To: -12}, {Action: proto.Target_BLOCK, Block: 2}}})
	if move(11, 0); rig.chain.Slot(1).Get(0) != 12 || wah.On() {
		t.Errorf("at the heel: %v, wah %v", rig.chain.Slot(1).Get(0), wah.On())
	}
	if move(11, 64); math.Abs(float64(rig.chain.Slot(1).Get(0)-6)) > 0.3 || !wah.On() {
		t.Errorf("half way: %v, wah %v", rig.chain.Slot(1).Get(0), wah.On())
	}
	// the foot is where it is, whatever the scene says
	ok(rig.SetScenes(context, &proto.SetScenesRequest{Scenes: []*proto.SceneFrom{{}, {}}}))
	ok(rig.Do(context, target(proto.Target_CHOOSE_SCENE, 1)))
	ok(rig.Set(context, &proto.SetRequest{Id: 1, Value: 3, Reach: proto.Reach_ACTIVE}))
	ok(rig.Do(context, target(proto.Target_CHOOSE_SCENE, 0)))
	if value := rig.chain.Slot(1).Get(0); math.Abs(float64(value-6)) > 0.3 {
		t.Errorf("the scene moved the pedal's knob to %v", value)
	}
	presets(t, rig, 3) // which has no treadle: the pedal is the volume, once it gets there
	if volume(rig) != 1 {
		t.Errorf("with another preset the volume is %v", volume(rig))
	}
	// the app is told, though not at every step
	move(7, 1, 30)
	bind(t, rig, false, &proto.Binding{Slot: target(proto.Target_EXPRESSION, 2), Targets: []*proto.Target{{Action: proto.Target_KNOB, Block: 1, From: -12, To: 12}}})
	move(20, 5, 6, 127)
	time.Sleep(400 * time.Millisecond)
	if value := rig.state.Get().Chain[0].Values[0]; value != 12 {
		t.Errorf("the app sees %v", value)
	}
}

func knobOf(rig *Rig, id uint32, name string) uint32 {
	return uint32(slices.IndexFunc(rig.chain.Slot(id).Kind.Parameters, func(parameter effect.Parameter) bool { return parameter.Name == name }))
}

// The same press by two ways counts once, and a controller that is gone holds nothing.
func TestTwoWays(t *testing.T) {
	context, ok := context.Background(), check(t)
	rig, _, _ := board(t, "overdrive")
	ok(rig.Do(context, target(proto.Target_SET_MODE, int(proto.Mode_STOMP))))
	at := began
	send := func(source string, value byte, after time.Duration) {
		one := message(controlChange, 80, value)
		at = at.Add(after)
		one.source, one.at = source, at
		rig.obey(one)
	}
	send("usb", 127, time.Second)
	send("bluetooth", 127, 20*time.Millisecond)
	send("usb", 0, 80*time.Millisecond)
	send("bluetooth", 0, 20*time.Millisecond)
	if rig.stands() != "." {
		t.Errorf("one press by two ways: %s", rig.stands())
	}
	send("bluetooth", 127, time.Second)
	if rig.stands() != "|" {
		t.Errorf("the other way alone: %s", rig.stands())
	}
	bind(t, rig, false, &proto.Binding{Slot: target(proto.Target_SWITCH, 0), Momentary: true, Targets: []*proto.Target{{Action: proto.Target_BLOCK, Block: 1, From: 1}}})
	send("bluetooth", 0, time.Second)
	if send("bluetooth", 127, time.Second); rig.stands() != "." {
		t.Errorf("held: %s", rig.stands())
	}
	rig.Present(&proto.Controller{Id: "bluetooth", Name: "Small", Connected: false})
	settle(rig)
	if rig.stands() != "|" {
		t.Errorf("the controller is gone, but holds: %s", rig.stands())
	}
}

// settle waits until all messages are obeyed.
func settle(rig *Rig) {
	for {
		rig.queue.mutex.Lock()
		done := rig.queue.count == 0 && !rig.queue.busy
		rig.queue.mutex.Unlock()
		if done {
			return
		}
		time.Sleep(time.Millisecond)
	}
}

// If the player likes, long presses and two at once do more.
func TestHold(t *testing.T) {
	context, ok := context.Background(), check(t)
	rig, _, pedal := open(t, t.TempDir())
	presets(t, rig, 0, 1, 2, 3, 5)
	ok(rig.Configure(context, &proto.Controls{Hold: true}))
	stage := func() *proto.Stage { return rig.state.Get().Stage }
	press := func(number byte, value byte) { rig.obey(message(controlChange, 80+number, value)) }
	press(2, 127)
	if rig.state.Get().Preset != 0 {
		t.Error("it did not wait for the foot to go")
	}
	if press(2, 0); rig.state.Get().Preset != 2 {
		t.Errorf("a short press leads to preset %d", rig.state.Get().Preset)
	}
	press(0, 127)
	if rig.obey(arrival{long: rig.presses}); !pedal.tuning {
		t.Error("a long press of the first is not the tuner")
	}
	press(0, 0)
	press(3, 127)
	rig.obey(arrival{long: rig.presses})
	if press(3, 0); stage().Mode != proto.Mode_STOMP || rig.state.Get().Preset != 2 {
		t.Errorf("a long press of the last leads to %v, preset %d", stage().Mode, rig.state.Get().Preset)
	}
	ok(rig.Do(context, target(proto.Target_SET_MODE, int(proto.Mode_PRESET))))
	press(3, 127)
	press(2, 127)
	press(2, 0)
	if press(3, 0); stage().Bank != 1 || rig.state.Get().Preset != 2 {
		t.Errorf("the last two lead to bank %d, preset %d", stage().Bank, rig.state.Get().Preset)
	}
	press(0, 127)
	press(1, 127)
	press(1, 0)
	if press(0, 0); stage().Bank != 0 || rig.state.Get().Preset != 2 {
		t.Errorf("the first two lead to bank %d, preset %d", stage().Bank, rig.state.Get().Preset)
	}
}

// Learning finds out what a switch and a pedal send.
func TestLesson(t *testing.T) {
	control := func(number uint32, values ...uint32) (all []trigger) {
		for _, value := range values {
			all = append(all, trigger{proto.Trigger_CONTROL_CHANGE, 1, number, value})
		}
		return all
	}
	note := func(value uint32) trigger { return trigger{proto.Trigger_NOTE, 1, 60, value} }
	program := []trigger{{proto.Trigger_PROGRAM_CHANGE, 1, 9, 0}}
	again, pedal, done := proto.Learning_AGAIN, proto.Learning_HEEL_TO_TOE, proto.Learning_DONE
	for name, test := range map[string]struct {
		presses  [][]trigger
		steps    []proto.Learning_Step
		press    proto.Control_Press
		released uint32
		pressed  uint32
		triggers int
	}{
		"momentary":            {[][]trigger{control(20, 127, 0)}, []proto.Learning_Step{done}, proto.Control_HOLDS, 0, 127, 1},
		"upside down":          {[][]trigger{control(20, 0, 127)}, []proto.Learning_Step{done}, proto.Control_HOLDS, 127, 0, 1},
		"another at each":      {[][]trigger{control(20, 127), control(20, 0), control(20, 127)}, []proto.Learning_Step{again, again, done}, proto.Control_TURNS, 0, 127, 1},
		"the same at each":     {[][]trigger{control(20, 0), control(20, 0)}, []proto.Learning_Step{again, done}, proto.Control_REPEATS, 0, 0, 1},
		"a slow foot":          {[][]trigger{control(20, 127), control(20, 0), control(20, 127, 0)}, []proto.Learning_Step{again, again, done}, proto.Control_HOLDS, 0, 127, 1},
		"a slow foot, quicker": {[][]trigger{control(20, 127), control(20, 0, 127, 0)}, []proto.Learning_Step{again, done}, proto.Control_HOLDS, 0, 127, 1},
		"program":              {[][]trigger{program}, []proto.Learning_Step{done}, proto.Control_REPEATS, 0, 0, 1},
		"note":                 {[][]trigger{{note(90), note(0)}}, []proto.Learning_Step{done}, proto.Control_HOLDS, 0, 90, 1},
		"note without an end":  {[][]trigger{{note(90)}}, []proto.Learning_Step{done}, proto.Control_TURNS, 0, 90, 1},
		"several at once":      {[][]trigger{append(program, control(5, 127, 0)...)}, []proto.Learning_Step{done}, proto.Control_REPEATS, 0, 0, 2},
		"pedal":                {[][]trigger{control(11, 60, 80, 90, 120), control(11, 90, 3, 50, 90, 125)}, []proto.Learning_Step{pedal, done}, proto.Control_MOVES, 3, 125, 1},
		"pedal the other way":  {[][]trigger{control(11, 60, 80, 90, 120), control(11, 127, 50, 90, 0)}, []proto.Learning_Step{pedal, done}, proto.Control_MOVES, 127, 0, 1},
	} {
		lesson, at := &lesson{}, time.Now()
		for i, press := range test.presses {
			for j, trigger := range press {
				lesson.hear(heard{"cable", trigger, at.Add(time.Duration(i)*2*time.Second + time.Duration(j)*10*time.Millisecond)})
			}
			if lesson.settle(); lesson.step != test.steps[i] {
				t.Errorf("%s: after %d the step is %v", name, i+1, lesson.step)
			}
		}
		if got := lesson.control; got.Press != test.press || got.Released != test.released || got.Pressed != test.pressed || len(got.Triggers) != test.triggers {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// While the app learns, nothing else happens. What was learned works, and is kept.
func TestLearn(t *testing.T) {
	background, ok := context.Background(), check(t)
	folder := t.TempDir()
	rig, _, pedal := open(t, folder)
	rig.Present(&proto.Controller{Id: "cable", Name: "Small one", Input: proto.Controller_DIN, Connected: true})
	limited, stop := context.WithTimeout(background, 20*time.Second)
	defer stop()
	learned, all := make(chan *proto.Learning, 100), []*proto.Learning{}
	go func() {
		defer close(learned)
		if err := rig.learn(limited, func(learning *proto.Learning) error { learned <- learning; return nil }, 200*time.Millisecond); err != nil {
			t.Error(err)
		}
	}()
	for learning := range learned {
		all = append(all, learning)
		if learning.Step != proto.Learning_DONE && learning.Last == nil {
			rig.Receive("cable", midi.Message{Status: controlChange, Data: [2]byte{50, 127}})
			rig.Receive("cable", midi.Message{Status: controlChange, Data: [2]byte{50, 0}})
		}
	}
	last := all[len(all)-1]
	if last.Step != proto.Learning_DONE || last.Controller != "Small one" || last.Last.Number != 50 || last.Known || pedal.switched != 0 {
		t.Fatalf("learned %v, the bypass was switched %d times", last, pedal.switched)
	}
	last.Control.Target = target(proto.Target_TUNER, 0)
	ok(rig.Configure(background, &proto.Controls{Switches: 6, Controls: []*proto.Control{last.Control, last.Control}}))
	if rig.obey(message(controlChange, 50, 127)); !pedal.tuning {
		t.Error("what was learned does nothing")
	}
	if controls := rig.state.Get().Controls; len(controls.Controls) != 1 || len(controls.Controllers) != 1 || len(rig.state.Get().Stage.Switches) != 6 {
		t.Errorf("the settings are %v", controls)
	}
	ok(rig.Do(background, target(proto.Target_SET_MODE, 2)))
	rig.later.Write()
	again, _, _ := open(t, folder)
	if state := again.state.Get(); len(state.Controls.Controls) != 1 || state.Controls.Switches != 6 || state.Stage.Mode != proto.Mode_SCENE {
		t.Errorf("after a start: %v", state)
	}
	// a phone that goes away ends it
	gone, leave := context.WithCancel(background)
	leave()
	if err := rig.learn(gone, func(*proto.Learning) error { return nil }, time.Second); err != nil || rig.learner.Load() != nil {
		t.Errorf("the phone left: %v", err)
	}
	// and so does one that is in a pocket
	if err := rig.learn(background, func(*proto.Learning) error { return nil }, time.Millisecond); err != nil || rig.learner.Load() != nil {
		t.Errorf("nothing came: %v", err)
	}
	for _, wrong := range []*proto.Controls{{Switches: 11}, {Channel: 17}, {Controls: []*proto.Control{{}}},
		{Controls: []*proto.Control{{Triggers: []*proto.Trigger{{Channel: 17}}, Target: target(proto.Target_TAP, 0)}}},
		{Controls: []*proto.Control{{Triggers: []*proto.Trigger{{Value: 200}}, Target: target(proto.Target_TAP, 0)}}},
		{Controls: []*proto.Control{{Triggers: []*proto.Trigger{{Sort: 3}}, Target: target(proto.Target_TAP, 0)}}},
		{Controls: []*proto.Control{{Triggers: []*proto.Trigger{{Number: 200}}, Target: target(proto.Target_TAP, 0)}}},
		{Controls: []*proto.Control{{Triggers: []*proto.Trigger{{}}, Target: target(proto.Target_TAP, 0), Press: proto.Control_MOVES}}},
		{Controls: []*proto.Control{{Triggers: []*proto.Trigger{{}}, Target: &proto.Target{Action: proto.Target_KNOB}}}},
	} {
		if _, err := rig.Configure(background, wrong); err == nil {
			t.Errorf("took %v", wrong)
		}
	}
}

func TestChannel(t *testing.T) {
	rig, _, pedal := open(t, t.TempDir())
	check(t)(rig.Configure(context.Background(), &proto.Controls{Channel: 3}))
	if rig.obey(message(controlChange, 50, 127)); pedal.switched != 0 {
		t.Error("it listens to another channel")
	}
	if rig.obey(message(controlChange+2, 50, 127)); pedal.switched != 1 {
		t.Error("it does not listen to its channel")
	}
}

// Ten seconds of an expression pedal that sends a thousand messages a second, while a
// switch is pressed and presets are loaded: no press is lost, the pedal is where it
// is, and there is little garbage.
func TestFlood(t *testing.T) {
	rig, _, pedal := board(t, "level", "overdrive", "delay", "plate", "chorus", "clean", "speaker-cabinet", "graphic-equalizer")
	states := new(atomic.Int32)
	context, stop := context.WithCancel(context.Background())
	defer stop()
	go func() { _ = rig.state.Watch(context, func(*proto.RigState) error { states.Add(1); return nil }) }()
	bind(t, rig, false, &proto.Binding{Slot: target(proto.Target_EXPRESSION, 0), Targets: []*proto.Target{{Action: proto.Target_KNOB, Block: 1, From: -12, To: 12}}})
	send := func(number, value byte) {
		rig.Receive("cable", midi.Message{Status: controlChange, Data: [2]byte{number, value}})
	}
	send(11, 1)
	send(11, 2)
	settle(rig)
	var before, after runtime.MemStats
	for range 20 { // until the rigs of the other tests have prepared their presets
		runtime.ReadMemStats(&before)
		time.Sleep(time.Second / 2)
		if runtime.ReadMemStats(&after); after.TotalAlloc-before.TotalAlloc < 20<<10 {
			break
		}
	}
	runtime.ReadMemStats(&before)
	states.Store(0)
	start := time.Now()
	for i := range 3000 {
		send(11, byte(1+i%126))
		time.Sleep(time.Until(start.Add(time.Duration(i) * time.Millisecond)))
	}
	settle(rig)
	runtime.ReadMemStats(&after)
	if garbage, seconds := after.TotalAlloc-before.TotalAlloc, time.Since(start).Seconds(); float64(garbage)/seconds > 60<<10 || float64(states.Load()) > 5*seconds+1 {
		t.Errorf("%d KB of garbage and %d states in %.1f seconds", garbage>>10, states.Load(), seconds)
	} else {
		t.Logf("%.0f KB of garbage and %.1f states a second", float64(garbage)/seconds/1024, float64(states.Load())/seconds)
	}
	// the rig is busy for so long that the messages of ten seconds wait
	rig.mu.Lock()
	presses := 0
	for i := range 10000 {
		if send(11, byte(1+rand.IntN(126))); i%100 == 0 {
			send(50, 127)
			send(50, 0)
			presses++
		}
	}
	send(11, 127)
	rig.mu.Unlock()
	settle(rig)
	if value := rig.chain.Slot(1).Get(0); pedal.switched != presses || value != 12 {
		t.Errorf("%d of %d presses, and the pedal at %v", pedal.switched, presses, value)
	}
}

// What changed is all that the app gets.
func TestFollowStage(t *testing.T) {
	rig, _, _ := board(t, "level", "overdrive")
	context, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	client := follower(t, rig)
	stream, err := client.Follow(context, &emptypb.Empty{})
	if err != nil {
		t.Fatal(err)
	}
	first, err := stream.Receive()
	if err != nil || first.Stage == nil || first.Controls == nil || first.Bindings == nil {
		t.Fatalf("at first came %v, %v", first, err)
	}
	check(t)(rig.Set(context, &proto.SetRequest{Id: 1, Value: 4}))
	check(t)(rig.Switch(context, &proto.SwitchRequest{Id: 1}))
	next, err := stream.Receive()
	if err != nil || next.Stage != nil || next.Controls != nil || next.Bindings != nil {
		t.Errorf("after a switch came %v, %v", next, err)
	}
	rig.obey(message(controlChange, 85, 2))
	for next.Stage == nil {
		if next, err = stream.Receive(); err != nil {
			t.Fatal(err)
		}
	}
	if next.Stage.Mode != proto.Mode_STOMP || next.Controls != nil {
		t.Errorf("after the mode changed came %v", next)
	}
	t.Logf("a state for one press: %d bytes", protobuf.Size(next))
}

func BenchmarkExpression(b *testing.B) {
	rig, _, _ := board(b, "level")
	bind(b, rig, false, &proto.Binding{Slot: target(proto.Target_EXPRESSION, 0), Targets: []*proto.Target{{Action: proto.Target_KNOB, Block: 1, From: -12, To: 12}}})
	b.ReportAllocs()
	for i := range b.N {
		rig.obey(arrival{source: "cable", message: midi.Message{Status: controlChange, Data: [2]byte{11, byte(i % 128)}}, at: began})
	}
}

// How long a press takes until the block hears of it.
func BenchmarkPress(b *testing.B) {
	rig, _, _ := board(b, "overdrive", "delay", "plate", "chorus", "clean", "speaker-cabinet", "graphic-equalizer", "level")
	if _, err := rig.Do(context.Background(), target(proto.Target_SET_MODE, int(proto.Mode_STOMP))); err != nil {
		b.Fatal(err)
	}
	for range b.N {
		before := rig.chain.Slots[0].On()
		rig.Receive("cable", midi.Message{Status: programChange})
		for rig.chain.Slots[0].On() == before {
			runtime.Gosched()
		}
	}
}

// One controller that is unplugged leaves the others.
func TestOneControllerGoes(t *testing.T) {
	rig, _, _ := board(t)
	for _, id := range []string{"one", "two"} {
		rig.Present(&proto.Controller{Id: id, Connected: true})
	}
	rig.Absent("one")
	if left := rig.state.Get().Controls.Controllers; len(left) != 1 || left[0].Id != "two" {
		t.Errorf("there are %v", left)
	}
}
