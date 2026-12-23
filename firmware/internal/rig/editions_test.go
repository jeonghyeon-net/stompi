package rig

import (
	"slices"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
)

// A preset from when a blend was the clean guitar at 100 sounds as it did, in every scene
// and under the foot, however often it is read and kept again.
func TestBlendOfOldPresets(t *testing.T) {
	const level, overdrive, driver, sustainer = 1, 2, 3, 4
	old := &proto.Preset{Name: "Old",
		Chain: []*proto.Block{
			{Id: level, Kind: "level", On: true, Values: []float32{7}},
			{Id: overdrive, Kind: "overdrive", On: true, Values: []float32{50, 60, 1, 30, 25}},
			{Id: driver, Kind: "bass-driver", On: true, Values: []float32{50, 50, 50, 50}}, // from before it had a blend
			{Id: sustainer, Kind: "sustainer", On: true, Values: []float32{80, 15, 200, 1.5, 0, 3}},
		},
		Knobs:  []*proto.Knob{{Block: level}, {Block: overdrive, Place: 4}},
		Scenes: []*proto.Scene{{Name: "Verse", Values: []float32{7, 25}}, {Name: "Chorus", Values: []float32{9, 70}}},
		Bindings: []*proto.Binding{{Slot: target(proto.Target_EXPRESSION, 0), Targets: []*proto.Target{
			{Action: proto.Target_KNOB, Block: sustainer, Knob: 4, From: 10, To: 100},
			{Action: proto.Target_KNOB, Block: sustainer, Knob: 0, From: 10, To: 100},
			{Action: proto.Target_BLOCK, Block: overdrive, To: 1},
		}}},
	}
	folder, check := t.TempDir(), check(t)
	rig, _, _ := open(t, folder)
	if err := rig.put(map[int]*proto.Preset{3: old}); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		rig.later.Write()
		rig, _, _ = open(t, folder)
		check(rig.Load(t.Context(), &proto.PresetRequest{Place: 3}))
		chain := rig.state.Get().Chain
		if values := chain[1].Values; !slices.Equal(values, []float32{50, 60, 1, 30, 75}) {
			t.Errorf("the overdrive has %v", values)
		}
		if values := chain[2].Values; !slices.Equal(values, effect.Find("bass-driver").Defaults()) {
			t.Errorf("the bass driver has %v", values)
		}
		if values := chain[3].Values; !slices.Equal(values, []float32{80, 15, 200, 1.5, 100, 3}) {
			t.Errorf("the sustainer has %v", values)
		}
		if targets := rig.bindings[0].Targets; targets[0].From != 90 || targets[0].To != 0 || targets[1].From != 10 || targets[1].To != 100 || targets[2].To != 1 {
			t.Errorf("the expression pedal moves %v", targets)
		}
		check(rig.Do(t.Context(), target(proto.Target_CHOOSE_SCENE, 1)))
		if loud, blend := rig.chain.Slot(level).Get(0), rig.chain.Slot(overdrive).Get(4); loud != 9 || blend != 30 {
			t.Errorf("in the second scene the level is %v and the blend %v", loud, blend)
		}
		check(rig.Do(t.Context(), target(proto.Target_CHOOSE_SCENE, 0)))
		check(rig.Save(t.Context(), &proto.SaveRequest{Place: 3, Name: "Old"}))
		check(rig.RenamePreset(t.Context(), &proto.SaveRequest{Place: 3, Name: "Older"}))
	}
	if saved := rig.presets[3]; saved.Edition != edition {
		t.Errorf("saved as %v", saved)
	}
}

// The models of old presets are calibrated, but not those where somebody has turned that off since.
func TestCalibrationOfOldPresets(t *testing.T) {
	at := calibration("neural-amp-modeler")
	for before, want := range []float32{1, 1, 0} {
		values := effect.Find("neural-amp-modeler").Defaults()
		values[at] = 0
		preset := &proto.Preset{Edition: uint32(before), Chain: []*proto.Block{
			{Id: 1, Kind: "neural-amp-modeler", Values: values},
			{Id: 2, Kind: "neural-amp-modeler", Values: values[:3:3]}, // from before it had the knob
			{Id: 3, Kind: "overdrive", Values: []float32{50, 60, 1, 30, 25}},
		}}
		renew(preset)
		if got := preset.Chain[0].Values[at]; got != want || len(preset.Chain[1].Values) != 3 || preset.Edition != edition {
			t.Errorf("of edition %d the calibration is %v, not %v", before, got, want)
		}
		if blend := preset.Chain[2].Values[4]; blend != map[bool]float32{true: 75, false: 25}[before == 0] {
			t.Errorf("of edition %d the blend is %v", before, blend)
		}
	}
}
