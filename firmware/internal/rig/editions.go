package rig

import (
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
)

// edition is how the knobs turn now.
const edition = 1

// renew has a preset of an older edition sound with the knobs of now as it did.
func renew(preset *proto.Preset) {
	if preset.Edition >= edition {
		return
	}
	preset.Edition = edition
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
