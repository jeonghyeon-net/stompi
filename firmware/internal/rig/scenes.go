package rig

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
	"github.com/jeonghyeon-net/stompi/firmware/internal/service"
	protobuf "google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

const (
	mostScenes = 8
	// turning is how long the knobs take from scene to scene.
	turning = 20 * time.Millisecond
)

// scenes are which blocks of the chain are on, and what some knobs are at, once for
// each part of a song. They change what the app edits: what a foot does is heard, and
// forgotten with the next scene.
type scenes struct {
	kept     []*proto.Scene
	scene    int                  // the one that plays
	previous int                  // and the one before
	chosen   int                  // how often one was chosen
	knobs    []*proto.Knob        // that have a value in each scene: replaced, not changed
	edited   map[uint32][]float32 // the values of the other knobs by block, without what the feet did
	bindings []*proto.Binding     // of the preset: also replaced
}

func newScenes() scenes {
	return scenes{kept: []*proto.Scene{{Name: "Scene 1"}}, edited: map[uint32][]float32{}}
}

// on reports whether a block is on in the scene that plays.
func (s *scenes) on(id uint32) bool { return !slices.Contains(s.kept[s.scene].Off, id) }

func (s *scenes) knob(id, parameter uint32) int {
	return slices.IndexFunc(s.knobs, func(knob *proto.Knob) bool { return knob.Block == id && knob.Place == parameter })
}

// says is where the scene that plays has a knob.
func (s *scenes) says(id, parameter uint32) float32 {
	if at := s.knob(id, parameter); at >= 0 {
		return s.kept[s.scene].Values[at]
	}
	return s.edited[id][parameter]
}

// differ gives a knob a value of its own in each scene.
func (s *scenes) differ(id, parameter uint32) {
	s.knobs = append(slices.Clone(s.knobs), &proto.Knob{Block: id, Place: parameter})
	for _, scene := range s.kept {
		scene.Values = append(scene.Values, s.edited[id][parameter])
	}
}

// keepSwitch notes that the app turned a block on or off.
func (s *scenes) keepSwitch(id uint32, on bool, reach proto.Reach) {
	for i, scene := range s.kept {
		if i != s.scene && reach != proto.Reach_ALL {
			continue
		}
		scene.Off = slices.DeleteFunc(scene.Off, func(off uint32) bool { return off == id })
		if !on {
			scene.Off = append(scene.Off, id)
		}
	}
}

// keepKnob notes that the app turned a knob. It reports whether the knob has got a value
// for each scene, or lost them.
func (s *scenes) keepKnob(slot *effect.Slot, parameter uint32, reach proto.Reach) bool {
	value, at, count := slot.Get(int(parameter)), s.knob(slot.ID, parameter), len(s.knobs)
	if at < 0 && reach == proto.Reach_ACTIVE && len(s.kept) > 1 && mayDiffer(slot.Kind.Parameters[parameter]) {
		s.differ(slot.ID, parameter)
		at = count
	}
	if at >= 0 && reach == proto.Reach_ALL {
		s.share(at)
		at = -1
	}
	if at >= 0 {
		s.kept[s.scene].Values[at] = value
	} else {
		s.edited[slot.ID][parameter] = value
	}
	return len(s.knobs) != count
}

func mayDiffer(parameter effect.Parameter) bool { return !parameter.Live && !parameter.Heavy }

// share has a knob the same in all scenes, as it is in the one that plays.
func (s *scenes) share(at int) {
	if knob := s.knobs[at]; int(knob.Place) < len(s.edited[knob.Block]) {
		s.edited[knob.Block][knob.Place] = s.kept[s.scene].Values[at]
	}
	s.knobs = slices.Delete(slices.Clone(s.knobs), at, at+1)
	for _, scene := range s.kept {
		scene.Values = slices.Delete(scene.Values, at, at+1)
	}
}

// inherit gives a block what the scenes and the bindings have for the one it replaces.
func (r *Rig) inherit(from, to uint32) {
	for _, scene := range r.kept {
		for i, off := range scene.Off {
			if off == from {
				scene.Off[i] = to
			}
		}
	}
	r.knobs = slices.Clone(r.knobs)
	for i, knob := range r.knobs {
		if knob.Block == from {
			r.knobs[i] = &proto.Knob{Block: to, Place: knob.Place}
		}
	}
	r.edited[to] = slices.Clone(r.edited[from])
	r.bindings = slices.Clone(r.bindings)
	for i, binding := range r.bindings {
		r.bindings[i] = protobuf.CloneOf(binding)
		r.bindings[i].Targets = withBlock(binding.Targets, from, to)
	}
	r.eachHeld(func(held *press) { held.targets = withBlock(held.targets, from, to) })
	r.tell(func(*proto.RigState) {})
	r.hold()
}

// withBlock are targets with another id for a block.
func withBlock(targets []*proto.Target, from, to uint32) []*proto.Target {
	targets = slices.Clone(targets)
	for i, target := range targets {
		if target.Block == from {
			targets[i] = protobuf.CloneOf(target)
			targets[i].Block = to
		}
	}
	return targets
}

// choose plays a scene, without what the feet did. Nothing is made or loaded for it.
func (r *Rig) choose(scene int) error {
	if scene < 0 || scene >= len(r.kept) {
		return errors.New("no such scene")
	}
	if scene != r.scene {
		r.previous, r.scene = r.scene, scene
	}
	r.chosen++
	for _, slot := range r.chain.Slots {
		// echoes go off before their knobs turn, and what comes on finds them turned
		on := r.on(slot.ID)
		if !on {
			slot.Switch(false)
		}
		for i, parameter := range slot.Kind.Parameters {
			if value := r.says(slot.ID, uint32(i)); !parameter.Live && slot.Get(i) != value {
				slot.Move(i, value, turning)
			}
		}
		slot.Switch(on)
	}
	r.hold()
	return nil
}

// part gives the knobs that a switch moved, and that were the same in all scenes, a value
// in each of them, so that one scene can keep what is heard. Where an expression pedal
// is, it is in all scenes.
func (r *Rig) part() {
	for _, slot := range r.chain.Slots {
		_, values := r.standing(slot)
		for i, parameter := range slot.Kind.Parameters {
			place := uint32(i)
			if mayDiffer(parameter) && values[i] != r.edited[slot.ID][i] && r.knob(slot.ID, place) < 0 && !r.treads(slot.ID, place) {
				r.differ(slot.ID, place)
			}
		}
	}
}

// sounding is the scene that is heard, with what the feet did.
func (r *Rig) sounding(name string) *proto.Scene {
	scene := &proto.Scene{Name: name, Values: slices.Clone(r.kept[r.scene].Values)}
	for _, slot := range r.chain.Slots {
		on, values := r.standing(slot)
		if !on {
			scene.Off = append(scene.Off, slot.ID)
		}
		for i, knob := range r.knobs {
			if knob.Block == slot.ID {
				scene.Values[i] = values[knob.Place]
			}
		}
	}
	return scene
}

// standing is whether a slot is on and where its knobs are, as it will be when no foot
// holds a switch any more.
func (r *Rig) standing(slot *effect.Slot) (on bool, all []float32) {
	on, all = slot.On(), values(slot)
	r.eachHeld(func(held *press) {
		if !held.momentary || held.chosen != r.chosen {
			return
		}
		for _, target := range held.targets {
			switch {
			case target.Block != slot.ID || !ofBlock(target):
			case target.Action == proto.Target_BLOCK:
				on = target.From >= 0.5
			case int(target.Knob) < len(all):
				all[target.Knob] = slot.Kind.Parameters[target.Knob].Fit(target.From)
			}
		}
	})
	return on, all
}

// values are where the knobs of a slot are.
func values(slot *effect.Slot) []float32 {
	all := make([]float32, len(slot.Kind.Parameters))
	for i := range all {
		all[i] = slot.Get(i)
	}
	return all
}

func (r *Rig) SetScenes(_ context.Context, request *proto.SetScenesRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(request.Scenes) == 0 || len(request.Scenes) > mostScenes {
		return service.Answer(fmt.Errorf("a preset has 1 to %d scenes", mostScenes))
	}
	places, copied := make([]int, len(r.kept)), false // of the scenes that are there, or -1
	for from := range places {
		places[from] = r.place(request.Scenes, from)
	}
	for i, wanted := range request.Scenes {
		if int(wanted.From) >= len(r.kept) {
			return service.Answer(errors.New("no such scene"))
		}
		copied = copied || int(wanted.From) == r.scene && places[r.scene] != i
	}
	if copied {
		r.part()
	}
	var all []*proto.Scene
	for i, wanted := range request.Scenes {
		scene := protobuf.CloneOf(r.kept[wanted.From])
		if int(wanted.From) == r.scene && places[r.scene] != i { // a copy of what is heard
			scene = r.sounding("")
		}
		scene.Name = sceneName(wanted, i)
		all = append(all, scene)
	}
	playing, before := places[r.scene], places[r.previous]
	next := min(r.scene, len(all)-1)
	r.kept, r.scene = all, max(playing, 0)
	r.bindings = slices.Clone(r.bindings)
	for i, binding := range r.bindings {
		r.bindings[i] = protobuf.CloneOf(binding)
		r.bindings[i].Targets = withScenes(binding.Targets, places)
	}
	r.bindings = slices.DeleteFunc(r.bindings, func(binding *proto.Binding) bool { return len(binding.Targets) == 0 })
	r.eachHeld(func(held *press) { held.targets = withScenes(held.targets, places) })
	if playing < 0 {
		if err := r.choose(next); err != nil {
			return service.Answer(err)
		}
	}
	if r.previous = before; before < 0 {
		r.previous = r.scene
	}
	for len(all) == 1 && len(r.knobs) > 0 {
		r.share(0)
	}
	r.sync(func(state *proto.RigState) { state.Changed = true })
	return service.Answer(nil)
}

func sceneName(wanted *proto.SceneFrom, place int) string {
	return cmp.Or(wanted.Name, fmt.Sprintf("Scene %d", place+1))
}

// place is where a scene goes, or -1 when it is not wanted any more. The one that keeps the
// name is the scene, and the others from there are copies.
func (r *Rig) place(all []*proto.SceneFrom, from int) (place int) {
	place = -1
	for i, wanted := range all {
		if int(wanted.From) != from {
			continue
		}
		if sceneName(wanted, i) == r.kept[from].Name {
			return i
		}
		if place < 0 {
			place = i
		}
	}
	return place
}

// withScenes are targets with the new places of the scenes, without those that are gone.
func withScenes(targets []*proto.Target, places []int) (all []*proto.Target) {
	for _, target := range targets {
		if number := int(target.Number); target.Action == proto.Target_CHOOSE_SCENE && number < len(places) {
			if places[number] < 0 {
				continue
			}
			target = protobuf.CloneOf(target)
			target.Number = uint32(places[number])
		}
		all = append(all, target)
	}
	return all
}

// pack makes a preset of what is heard in the scene that plays, and of the others. Its
// chain is as in the first scene, which is how it starts.
func (r *Rig) pack() *proto.Preset {
	if len(r.kept) > 1 {
		r.part()
	}
	for _, slot := range r.chain.Slots {
		_, r.edited[slot.ID] = r.standing(slot)
	}
	r.kept[r.scene] = r.sounding(r.kept[r.scene].Name)
	now := r.state.Get()
	known := func(id uint32) bool { return find(now.Chain, id) >= 0 }
	for i := len(r.knobs) - 1; i >= 0; i-- {
		if !known(r.knobs[i].Block) {
			r.share(i)
		}
	}
	preset := &proto.Preset{Tempo: now.Tempo, Knobs: r.knobs}
	for _, scene := range r.kept {
		scene.Off = slices.DeleteFunc(scene.Off, func(id uint32) bool { return !known(id) })
		preset.Scenes = append(preset.Scenes, protobuf.CloneOf(scene))
	}
	for _, binding := range r.bindings {
		binding = protobuf.CloneOf(binding)
		binding.Targets = slices.DeleteFunc(binding.Targets, func(target *proto.Target) bool { return ofBlock(target) && !known(target.Block) })
		if len(binding.Targets) > 0 {
			preset.Bindings = append(preset.Bindings, binding)
		}
	}
	r.bindings = preset.Bindings
	first := r.kept[0]
	for _, block := range now.Chain {
		block = protobuf.CloneOf(block)
		block.On, block.Values = !slices.Contains(first.Off, block.Id), slices.Clone(r.edited[block.Id])
		for i, knob := range r.knobs {
			if knob.Block == block.Id {
				block.Values[knob.Place] = first.Values[i]
			}
		}
		preset.Chain = append(preset.Chain, block)
	}
	return preset
}

// unpack takes the scenes and the bindings out of a preset, of which the first scene
// starts. The chain tells how that one is: an older pedal may have changed it.
func (r *Rig) unpack(preset *proto.Preset, chain []*proto.Block) {
	preset = protobuf.CloneOf(preset)
	r.scenes = newScenes()
	if len(preset.Scenes) > 0 {
		r.kept = preset.Scenes[:min(len(preset.Scenes), mostScenes)]
	}
	r.bindings = preset.Bindings
	var values []float32
	for i, knob := range preset.Knobs {
		at := find(chain, knob.Block)
		if at < 0 || int(knob.Place) >= len(chain[at].Values) {
			continue
		}
		value := chain[at].Values[knob.Place]
		for _, scene := range r.kept {
			for len(scene.Values) <= i {
				scene.Values = append(scene.Values, value)
			}
			scene.Values[len(values)] = scene.Values[i]
		}
		r.knobs, values = append(r.knobs, knob), append(values, value)
	}
	for _, scene := range r.kept {
		scene.Values = scene.Values[:len(values)]
	}
	r.kept[0].Values, r.kept[0].Off = values, nil
	for _, block := range chain {
		if !block.On {
			r.kept[0].Off = append(r.kept[0].Off, block.Id)
		}
	}
}
