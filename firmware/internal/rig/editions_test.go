package rig

import (
	"math"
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
		if values := chain[2].Values; !slices.Equal(values, []float32{50, 37.5, 50, 50, 0, 30, 80}) {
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
	for before, want := range []float32{1, 1, 0, 0} {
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

// What a knob did before the third edition it does since then at another place, and a blend
// that is the right way round already stays.
func TestTurnedKnobsOfOldPresets(t *testing.T) {
	const gate, driver, strings, swell = 1, 2, 3, 4
	preset := &proto.Preset{Edition: 2,
		Chain: []*proto.Block{
			{Id: gate, Kind: "noise-gate", Values: []float32{-45, 4, 0.3, 50, 200, -40}},
			{Id: driver, Kind: "bass-driver", Values: []float32{50, 60, 50, 50, 0, 30, 80}},
			{Id: strings, Kind: "muted-strings", Values: []float32{220, 60, 2500, 20, 100, 90}},
			{Id: swell, Kind: "swell", Values: []float32{450, 100, 20, 100}},
		},
		Knobs:    []*proto.Knob{{Block: gate, Place: 5}},
		Scenes:   []*proto.Scene{{Values: []float32{0}}},
		Bindings: []*proto.Binding{{Targets: []*proto.Target{{Action: proto.Target_KNOB, Block: driver, Knob: 1, From: 10, To: 100}}}},
	}
	for range 2 {
		renew(preset)
		for i, want := range [][]float32{{-45, 4, 0.3, 50, 200, 40}, {50, 50, 50, 50, 0, 30, 80}, {220, 60, 2500, 20, 100, 90}, {450, 100, 20, 100}} {
			if values := preset.Chain[i].Values; !slices.Equal(values, want) {
				t.Errorf("%s has %v, not %v", preset.Chain[i].Kind, values, want)
			}
		}
		if values := preset.Scenes[0].Values; values[0] != 0 {
			t.Errorf("the scene has %v", values)
		}
		if target := preset.Bindings[0].Targets[0]; target.From != 0 || target.To != 100 {
			t.Errorf("the pedal moves %v", target)
		}
	}
	for _, kinds := range turned {
		for kind, knobs := range kinds {
			for name := range knobs {
				if !slices.ContainsFunc(effect.Find(kind).Parameters, func(parameter effect.Parameter) bool { return parameter.Name == name }) {
					t.Errorf("%s has no %s", kind, name)
				}
			}
		}
	}
}

// Only what was turned since a preset was saved is turned, and what the player has set stays.
func TestEachEditionTurnsItsOwnKnobs(t *testing.T) {
	preset := &proto.Preset{Edition: 3, Chain: []*proto.Block{
		{Id: 1, Kind: "noise-gate", Values: []float32{-45, 4, 0.3, 50, 200, 40}},
		{Id: 2, Kind: "analog", Values: []float32{340, 0, 82, 68, 40, 1500, 24, 0.6, 55}},
		{Id: 3, Kind: "analog", Values: []float32{340, 0, 82, 68, 100, 8000, 0, 0.6, 55}},
	}}
	renew(preset)
	for i, want := range [][]float32{
		{-45, 4, 0.3, 50, 200, 40},
		{340, 0, 82, 68, 20, 5000, 10, 0.6, 55},
		{340, 0, 82, 68, 100, 5000, 0, 0.6, 55},
	} {
		if values := preset.Chain[i].Values; !slices.Equal(values, want) {
			t.Errorf("%s has %v, not %v", preset.Chain[i].Kind, values, want)
		}
	}
}

// The compressor has other ranges since the fifth edition: what lies outside comes to their
// ends when the block is made, and what nobody has turned stands where it does now.
func TestCompressorOfOldPresets(t *testing.T) {
	preset := &proto.Preset{Edition: 4, Chain: []*proto.Block{
		{Id: 1, Kind: "compressor", Values: []float32{-42, 8, 3, 45, 200, 400, 12.5, 100}},
		{Id: 2, Kind: "compressor", Values: []float32{-10, 20, 60, 500, 5000, 150, 36, 40}},
		{Id: 3, Kind: "compressor", Values: []float32{-50, 1, 30, 1, 10, 4000, 10, 0}},
	}}
	renew(preset)
	kind := effect.Find("compressor")
	for i, want := range [][]float32{
		{-42, 8, 0, 30, 200, 60, 12, 100, 0},
		{-20, 10, 100, 30, 1200, 150, 23, 40, 0},
		{-50, 1, 25, 1, 100, 4000, 8, 0, 0},
	} {
		slot := effect.NewSlot(1, kind, kind.New(), true, preset.Chain[i].Values)
		for place, value := range want {
			if got := slot.Get(place); got != value {
				t.Errorf("%s of the %d. compressor is %v, not %v", kind.Parameters[place].Name, i+1, got, value)
			}
		}
	}
}

// A cut near the end of its knob lets go since the fifth edition: the knob moves to where it cuts
// at the frequency it had.
func TestLooseCutsOfOldPresets(t *testing.T) {
	preset := &proto.Preset{Edition: 4, Chain: []*proto.Block{{Id: 1, Kind: "tape", Values: []float32{480, 0, 78, 65, 100, 7000}}}}
	for _, cut := range [][2]float64{{100, 7000}, {20, 20000}, {60, 9000}, {400, 3000}} {
		preset.Edition = 4
		preset.Chain[0].Values[4], preset.Chain[0].Values[5] = float32(cut[0]), float32(cut[1])
		renew(preset)
		low, high := float64(preset.Chain[0].Values[4]), float64(preset.Chain[0].Values[5])
		if low < 60 || high > 8000 {
			t.Errorf("%v Hz: the knobs are turned to %.0f and %.0f", cut, low, high)
		}
		near := max(1-math.Log2(low/60), 0)
		low *= math.Exp2(near * near * math.Log2(10./60))
		near = max(1-math.Log2(8000/high), 0)
		high *= math.Exp2(near * near * math.Log2(22000./8000))
		if math.Abs(low/cut[0]-1) > 0.01 || math.Abs(high/cut[1]-1) > 0.01 {
			t.Errorf("%v Hz are %.0f and %.0f Hz now", cut, low, high)
		}
	}
}
