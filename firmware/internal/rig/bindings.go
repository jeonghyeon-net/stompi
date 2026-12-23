package rig

import (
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

const mostTargets = 8

func ofBlock(target *proto.Target) bool {
	return target.Action == proto.Target_BLOCK || target.Action == proto.Target_KNOB
}

// binding is what a switch or an expression pedal does in the mode for the blocks: what
// the preset says, or what holds everywhere, or what makes sense for the chain.
func (r *Rig) binding(action proto.Target_Action, number int) *proto.Binding {
	mine := func(binding *proto.Binding) bool {
		return binding.Slot.Action == action && int(binding.Slot.Number) == number
	}
	for _, all := range [][]*proto.Binding{r.bindings, r.controls.Bindings} {
		if at := slices.IndexFunc(all, mine); at >= 0 {
			return all[at]
		}
	}
	target := r.usualPedal(number)
	if action == proto.Target_SWITCH {
		target = r.usualSwitch(number)
	}
	if target == nil {
		return nil
	}
	return &proto.Binding{Targets: []*proto.Target{target}}
}

// usualSwitch is a block that a player steps on. Each has its place among the switches. One
// that the player gave a switch of its own leaves that, and one whose switch does something
// else goes to the first that is free.
func (r *Rig) usualSwitch(number int) *proto.Target {
	usual, _ := r.usualSwitches()
	if number >= mostSwitches || usual[number] == 0 {
		return nil
	}
	return &proto.Target{Action: proto.Target_BLOCK, Block: usual[number], To: 1}
}

// usualSwitches are the blocks that the switches have without a binding, and which switches
// have one.
func (r *Rig) usualSwitches() (usual [mostSwitches]uint32, taken [mostSwitches]bool) {
	var own []uint32
	for _, all := range [][]*proto.Binding{r.bindings, r.controls.Bindings} {
		for _, binding := range all {
			if binding.Slot.Action != proto.Target_SWITCH {
				continue
			}
			taken[binding.Slot.Number] = true
			if targets := binding.Targets; int(binding.Slot.Number) < r.count() && len(targets) == 1 && targets[0].Action == proto.Target_BLOCK {
				own = append(own, targets[0].Block)
			}
		}
	}
	var moved []uint32
	for place, id := range r.seats {
		switch {
		case slices.Contains(own, id) || !r.steppedOn(id):
		case place < r.count() && !taken[place]:
			usual[place] = id
		default:
			moved = append(moved, id)
		}
	}
	for place := range usual {
		if len(moved) > 0 && usual[place] == 0 && !taken[place] {
			usual[place], moved = moved[0], moved[1:]
		}
	}
	return usual, taken
}

// steppedOn reports whether the chain has a block that a player steps on: not the amplifier
// with its cabinet and equalizer, nor a tool.
func (r *Rig) steppedOn(id uint32) bool {
	slot := r.chain.Slot(id)
	return slot != nil && !slices.Contains([]string{"amplifier", "cabinet", "equalizer", "utility"}, slot.Kind.Group)
}

// seat gives the blocks that are new in the chain their places among the switches: that of
// the block they replace, or the first switch that has nothing to do. The others stay where
// the foot knows them, and one that comes back has its place again.
func (r *Rig) seat(before []*proto.Block) {
	if r.seats == nil { // a preset from before they had places: they follow the chain
		for _, slot := range r.chain.Slots {
			if r.steppedOn(slot.ID) {
				r.seats = append(r.seats, slot.ID)
			}
		}
	}
	seats, slots := slices.Clone(r.seats), r.chain.Slots
	for i, slot := range slots {
		if len(before) != len(slots) || slices.Contains(seats, slot.ID) || r.chain.Slot(before[i].Id) != nil {
			continue
		}
		if place := slices.Index(seats, before[i].Id); place >= 0 {
			seats[place] = slot.ID
		}
	}
	for _, slot := range slots {
		if !r.steppedOn(slot.ID) || slices.Contains(seats, slot.ID) {
			continue
		}
		r.seats = seats
		usual, taken := r.usualSwitches()
		place := 0
		for place < len(seats) && r.steppedOn(seats[place]) || place < mostSwitches && (taken[place] || usual[place] != 0) {
			place++
		}
		seats = append(seats, make([]uint32, max(0, place+1-len(seats)))...)
		seats[place] = slot.ID
	}
	r.seats = seats
}

// seated are the blocks in the places that they have among the switches, or 0.
func (r *Rig) seated() (all []uint32) {
	for place, id := range r.seats {
		if r.steppedOn(id) {
			all = append(all, make([]uint32, place+1-len(all))...)
			all[place] = id
		}
	}
	return all
}

// usualPedal is the first treadle of the chain for the first expression pedal, and else
// the volume.
func (r *Rig) usualPedal(number int) *proto.Target {
	if number > 1 {
		return nil
	}
	for i, slot := range r.chain.Slots {
		at := slices.IndexFunc(slot.Kind.Parameters, func(parameter effect.Parameter) bool { return parameter.Treadle })
		if number == 0 && at >= 0 && !slices.Contains(r.chain.Idle(i), uint32(at)) {
			parameter := slot.Kind.Parameters[at]
			return &proto.Target{Action: proto.Target_KNOB, Block: slot.ID, Knob: uint32(at), From: parameter.Min, To: parameter.Max}
		}
	}
	return &proto.Target{Action: proto.Target_VOLUME, To: 1}
}

// does is what a switch does in the mode that is on.
func (r *Rig) does(number int) deed {
	switch place := r.bank*r.count() + number; {
	case r.mode == proto.Mode_STOMP:
		binding := r.binding(proto.Target_SWITCH, number)
		return deed{targets: binding.GetTargets(), momentary: binding.GetMomentary(), bound: true}
	case r.mode == proto.Mode_SCENE && number < len(r.kept):
		return only(&proto.Target{Action: proto.Target_CHOOSE_SCENE, Number: uint32(number)})
	case r.mode == proto.Mode_PRESET && number < r.count() && place < places && r.presets[place] != nil:
		return only(&proto.Target{Action: proto.Target_LOAD_PRESET, Number: uint32(place)})
	}
	if r.mode == proto.Mode_LOOPER {
		if target := r.worksLooper(number); target != nil {
			return only(target)
		}
	}
	return deed{}
}

// stage is what the feet have before them.
func (r *Rig) stage(state *proto.RigState) *proto.Stage {
	stage := &proto.Stage{Mode: r.mode, Scene: uint32(r.scene), Knobs: r.knobs, Bank: uint32(r.bank), Tuner: r.tuning,
		Volume: float32frombits(&r.volume), Pressed: r.arrived, Presses: protobuf.Uint32(r.arrivals),
		Boards: &proto.Boards{Count: r.boards, Unsaved: r.unsaved.count, Preset: r.unsaved.state.GetPreset()}}
	for number := range r.treadles {
		if treadle := &r.treadles[number]; treadle.known.Load() {
			waits := r.waits(number)
			stage.Treads = append(stage.Treads, &proto.Tread{Number: uint32(number), Position: float32frombits(&treadle.position), Waits: waits})
			stage.Waits = stage.Waits || waits
		}
	}
	for _, scene := range r.kept {
		stage.Scenes = append(stage.Scenes, scene.Name)
	}
	for number := range r.count() {
		drawn := &proto.Switch{}
		if targets := r.does(number).targets; len(targets) > 0 {
			drawn.Target, drawn.On, drawn.Name = targets[0], r.lit(state, targets[0]), r.called(targets[0])
			if r.mode == proto.Mode_STOMP {
				if name := r.binding(proto.Target_SWITCH, number).Name; name != "" {
					drawn.Name = name
				}
			}
		}
		stage.Switches = append(stage.Switches, drawn)
	}
	return stage
}

// names are what the app calls the targets that have no name of their own.
var names = map[proto.Target_Action]string{
	proto.Target_VOLUME:          "Volume",
	proto.Target_TAP:             "Tap tempo",
	proto.Target_TUNER:           "Tuner",
	proto.Target_BYPASS:          "Bypass",
	proto.Target_LOOP_RECORD:     "Record",
	proto.Target_LOOP_PLAY:       "Play",
	proto.Target_LOOP_CLEAR:      "Clear",
	proto.Target_LOOP_UNDO:       "Undo",
	proto.Target_LOOP:            "Looper",
	proto.Target_LOOP_ONCE:       "Once",
	proto.Target_LOOP_HALF:       "Half speed",
	proto.Target_LOOP_REVERSE:    "Reverse",
	proto.Target_PREVIOUS:        "Previous",
	proto.Target_NEXT:            "Next",
	proto.Target_PREVIOUS_SCENE:  "Previous scene",
	proto.Target_NEXT_SCENE:      "Next scene",
	proto.Target_PREVIOUS_PRESET: "Previous preset",
	proto.Target_NEXT_PRESET:     "Next preset",
	proto.Target_PREVIOUS_BANK:   "Previous bank",
	proto.Target_NEXT_BANK:       "Next bank",
	proto.Target_NEXT_MODE:       "Next mode",
}

func (r *Rig) called(target *proto.Target) string {
	number := int(target.Number)
	switch target.Action {
	case proto.Target_BLOCK:
		if slot := r.slotOf(target); slot != nil {
			return slot.Kind.Title
		}
	case proto.Target_KNOB:
		if slot := r.slotOf(target); slot != nil {
			return slot.Kind.Parameters[target.Knob].Title
		}
	case proto.Target_CHOOSE_SCENE:
		if number < len(r.kept) {
			return r.kept[number].Name
		}
	case proto.Target_LOAD_PRESET:
		if number < places {
			return r.presets[number].GetName()
		}
	case proto.Target_SET_MODE:
		return []string{"Presets", "Stomps", "Scenes", "Looper"}[number]
	case proto.Target_SHOW_BANK:
		return fmt.Sprintf("Bank %d", number+1)
	}
	return names[target.Action]
}

func (r *Rig) Bind(_ context.Context, request *proto.BindRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	binding := protobuf.CloneOf(request.Binding)
	if err := r.check(binding, request.Everywhere); err != nil {
		return service.Answer(err)
	}
	all := r.bindings
	if request.Everywhere {
		all = r.controls.Bindings
	}
	all = slices.DeleteFunc(slices.Clone(all), func(old *proto.Binding) bool {
		return old.Slot.Action == binding.Slot.Action && old.Slot.Number == binding.Slot.Number
	})
	if len(binding.Targets) > 0 {
		all = append(all, binding)
	}
	if request.Everywhere {
		r.controls = protobuf.CloneOf(r.controls)
		r.controls.Bindings = all
		r.keepControls()
	} else {
		r.bindings = all
	}
	r.sync(func(state *proto.RigState) { state.Changed = state.Changed || !request.Everywhere })
	r.hold()
	return service.Answer(nil)
}

// check refuses what a foot cannot do, and gives a block and the volume their ends if they
// have none.
func (r *Rig) check(binding *proto.Binding, everywhere bool) error {
	most := map[proto.Target_Action]uint32{proto.Target_SWITCH: mostSwitches, proto.Target_EXPRESSION: pedals}
	slot := binding.GetSlot()
	if slot.GetNumber() >= most[slot.GetAction()] {
		return errors.New("only switches and expression pedals can be bound")
	}
	pedal := slot.GetAction() == proto.Target_EXPRESSION
	if len(binding.Targets) > mostTargets || binding.Smoothing > 500 || !(binding.Curve >= -3 && binding.Curve <= 3) {
		return errors.New("that is more than a switch or a pedal can do")
	}
	for _, target := range binding.Targets {
		if err := r.checkTarget(target); err != nil {
			return err
		}
		if ofBlock(target) && everywhere {
			return errors.New("another preset has other blocks: bind this one in the preset")
		}
		if pedal && !ofBlock(target) && target.Action != proto.Target_VOLUME {
			return errors.New("an expression pedal moves knobs, blocks and the volume")
		}
		if target.Action == proto.Target_SWITCH || target.Action == proto.Target_EXPRESSION {
			return errors.New("a switch cannot be bound to a switch")
		}
	}
	return nil
}

func (r *Rig) checkTarget(target *proto.Target) error {
	switch action := target.Action; {
	case ofBlock(target):
		return r.checkBlock(target)
	case action == proto.Target_VOLUME:
		fromOffToOn(target)
	case action == proto.Target_CHOOSE_SCENE && target.Number >= mostScenes:
		return errors.New("no such scene")
	case (action == proto.Target_LOAD_PRESET || action == proto.Target_SHOW_BANK) && target.Number >= places:
		return errors.New("no such preset")
	case action == proto.Target_SET_MODE && int(target.Number) >= len(proto.Mode_name):
		return errors.New("no such mode")
	case action <= proto.Target_NOTHING || action == proto.Target_EXPRESSION || action > proto.Target_LOOP_REVERSE:
		return errors.New("nothing that a foot can do")
	}
	return nil
}

func fromOffToOn(target *proto.Target) {
	if target.From == target.To {
		target.From, target.To = 0, 1
	}
	target.From, target.To = min(max(target.From, 0), 1), min(max(target.To, 0), 1)
}

func (r *Rig) checkBlock(target *proto.Target) error {
	slot := r.slotOf(target)
	if slot == nil {
		return errors.New("no such block or knob")
	}
	if target.Action == proto.Target_BLOCK {
		fromOffToOn(target)
		return nil
	}
	parameter := slot.Kind.Parameters[target.Knob]
	if parameter.Heavy {
		return fmt.Errorf("%s takes the pedal a while: a foot cannot turn it", parameter.Title)
	}
	target.From, target.To = min(max(target.From, parameter.Min), parameter.Max), min(max(target.To, parameter.Min), parameter.Max)
	return nil
}

// slotOf is the slot of a target's block, or nil when the chain has no such block or
// it no such knob, as in a preset of a newer pedal.
func (r *Rig) slotOf(target *proto.Target) *effect.Slot {
	slot := r.chain.Slot(target.Block)
	if slot != nil && target.Action == proto.Target_KNOB && int(target.Knob) >= len(slot.Kind.Parameters) {
		return nil
	}
	return slot
}

func (r *Rig) Do(_ context.Context, target *proto.Target) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if isVolume(target) {
		return service.Answer(r.askVolume(target.To))
	}
	target, r.moment, r.sender = protobuf.CloneOf(target), time.Now(), ""
	if err := r.checkTarget(target); err != nil {
		return service.Answer(err)
	}
	return service.Answer(r.act(only(target), true))
}
