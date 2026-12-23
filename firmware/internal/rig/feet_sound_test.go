package rig

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
)

// heldChord plays a chord that is held through the engine, without any attack.
type heldChord struct {
	engine *effect.Engine
	at     int
	last   [2]float64
}

// largest is the largest step from one sample to the next in what comes out.
func (h *heldChord) largest(seconds float64) (step float64) {
	frames := make([]int32, 2*effect.Frames)
	for range int(seconds * effect.Rate / effect.Frames) {
		for i := range effect.Frames {
			at := 2 * math.Pi * float64(h.at) / effect.Rate
			frames[2*i] = int32((0.1*math.Sin(110*at) + 0.06*math.Sin(164.8*at) + 0.04*math.Sin(220*at) + 0.02*math.Sin(660*at)) * (1 << 31))
			h.at++
		}
		h.engine.Run(frames, func([]float32) {})
		for i, frame := range frames {
			now := float64(frame) / (1 << 31)
			step, h.last[i%2] = max(step, math.Abs(now-h.last[i%2])), now
		}
	}
	return step
}

// withFiles is a rig with a file for each kind that plays one, and which they are.
func withFiles(t *testing.T) (*Rig, *effect.Engine, map[string]string) {
	folder := t.TempDir()
	model, err := os.ReadFile("../neural-amp-modeler/testdata/a1_nano.nam")
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, kind := range effect.Kinds() {
		if kind.Files == "" {
			continue
		}
		name, data := "response.wav", waves(effect.Rate, 1, effect.Rate/10, 1)
		if kind.Name == "neural-amp-modeler" {
			name, data = "model.nam", model
		}
		files[kind.Name] = name
		if err := os.MkdirAll(filepath.Join(folder, kind.Files), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, kind.Files, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rig, engine, _ := open(t, folder)
	return rig, engine, files
}

// Every kind goes off and comes on with a scene while a chord is held, and nothing of
// that is heard as a click.
func TestEveryKindInScenes(t *testing.T) {
	for _, kind := range effect.Kinds() {
		t.Run(kind.Name, func(t *testing.T) {
			t.Parallel()
			context, ok := context.Background(), check(t)
			rig, engine, files := withFiles(t)
			ok(rig.Add(context, &proto.AddRequest{Kind: kind.Name, File: files[kind.Name]}))
			ok(rig.SetScenes(context, &proto.SetScenesRequest{Scenes: []*proto.SceneFrom{{Name: "Verse"}, {Name: "Chorus"}}}))
			ok(rig.Switch(context, &proto.SwitchRequest{Id: 1}))
			ok(rig.Do(context, target(proto.Target_SET_MODE, int(proto.Mode_SCENE))))
			chord := &heldChord{engine: engine}
			chord.largest(0.5)
			still, most := chord.largest(0.3), 0.0
			for round := range 2 {
				stomp(rig, 1)
				comes := chord.largest(0.3)
				chord.largest(1.7)
				still = max(still, chord.largest(3-2*float64(round)))
				stomp(rig, 0)
				goes := chord.largest(0.2)
				chord.largest(1)
				most = max(most, comes, goes)
			}
			if most > 1.3*still {
				t.Errorf("a scene makes a step of %.4f, and %.4f is usual", most, still)
			}
		})
	}
}

// So it is with a whole board, of which a scene turns several blocks on and off and moves
// some knobs.
func TestBoardInScenes(t *testing.T) {
	context, ok := context.Background(), check(t)
	rig, engine, _ := board(t, "overdrive", "clean", "speaker-cabinet", "studio-chorus", "widener", "delay", "plate")
	ok(rig.SetScenes(context, &proto.SetScenesRequest{Scenes: []*proto.SceneFrom{{Name: "Verse"}, {Name: "Chorus"}}}))
	for _, off := range []uint32{4, 5, 6} {
		ok(rig.Switch(context, &proto.SwitchRequest{Id: off}))
	}
	ok(rig.Do(context, target(proto.Target_CHOOSE_SCENE, 1)))
	ok(rig.Switch(context, &proto.SwitchRequest{Id: 1}))
	for _, one := range []struct {
		block uint32
		knob  string
		value float32
	}{{2, "gain", 60}, {4, "depth", 90}, {7, "mix", 60}} {
		ok(rig.Set(context, &proto.SetRequest{Id: one.block, Param: knobOf(rig, one.block, one.knob), Value: one.value, Reach: proto.Reach_ACTIVE}))
	}
	chord := &heldChord{engine: engine}
	still, most := 0.0, 0.0
	for round := range 6 {
		ok(rig.Do(context, target(proto.Target_CHOOSE_SCENE, round%2)))
		comes := chord.largest(0.3)
		if round > 0 {
			most = max(most, comes)
		}
		chord.largest(1)
		still = max(still, chord.largest(1.5))
	}
	if most > 1.3*still {
		t.Errorf("a scene makes a step of %.4f, and %.4f is usual", most, still)
	}
}
