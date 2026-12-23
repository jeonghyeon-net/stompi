package rig

import (
	"slices"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
)

// edition is how the knobs turn now.
const edition = 2

// renew has a preset of an older edition sound with the knobs of now as it did, but for
// its models of amps: before 2 they got the guitar far too hot unless somebody saw to it.
func renew(preset *proto.Preset) {
	if preset.Edition >= edition {
		return
	}
	for _, block := range preset.Chain {
		if at := calibration(block.Kind); at >= 0 && at < len(block.Values) {
			block.Values[at] = 1
		}
	}
	before := preset.Edition
	preset.Edition = edition
	if before > 0 {
		return
	}
	kinds := map[uint32]*effect.Kind{}
	renewed := func(block, place uint32, value float32) float32 {
		if kind := kinds[block]; kind != nil && int(place) < len(kind.Parameters) && kind.Parameters[place].Name == "blend" {
			return 100 - value
		}
		return value
	}
	for _, block := range preset.Chain {
		kinds[block.Id] = effect.Find(block.Kind)
		for place, value := range block.Values {
			block.Values[place] = renewed(block.Id, uint32(place), value)
		}
	}
	for _, scene := range preset.Scenes {
		for i, knob := range preset.Knobs[:min(len(preset.Knobs), len(scene.Values))] {
			scene.Values[i] = renewed(knob.Block, knob.Place, scene.Values[i])
		}
	}
	for _, binding := range preset.Bindings {
		for _, target := range binding.Targets {
			if target.Action == proto.Target_KNOB {
				target.From, target.To = renewed(target.Block, target.Knob, target.From), renewed(target.Block, target.Knob, target.To)
			}
		}
	}
}

// calibration is the place of the knob of a kind that calibrates its input, or -1.
func calibration(kind string) int {
	if found := effect.Find(kind); found != nil {
		return slices.IndexFunc(found.Parameters, func(parameter effect.Parameter) bool { return parameter.Name == "calibrate" })
	}
	return -1
}
