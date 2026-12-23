package rig

import (
	"cmp"
	"errors"
	"slices"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
	protobuf "google.golang.org/protobuf/proto"
)

// press is a foot on a switch.
type press struct {
	source string
	from   trigger
	number int // of the switch, or -1 for what is no switch
	deed
	id     int
	chosen int // how often a scene was chosen until then
}

// deed is what a press does.
type deed struct {
	targets   []*proto.Target
	momentary bool
	bound     bool // by the player, so that a scene goes back when it is pressed again
}

func only(target *proto.Target) deed { return deed{targets: []*proto.Target{target}} }

// step does what a message says that a switch sent. One that holds also tells when the
// foot goes.
func (r *Rig) step(arrival arrival, target *proto.Target, down, holds bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.moment, r.sender = arrival.at, arrival.source
	from, _ := triggerOf(arrival.message)
	from.value = 0
	now := press{source: arrival.source, from: from, number: -1, deed: only(target)}
	if target.Action == proto.Target_SWITCH {
		now.number = int(target.Number)
		now.deed = r.does(now.number)
	}
	switch at := r.heldBy(now.source, from); {
	case !holds:
		r.arrive(target, from)
		now.momentary = false
		return r.act(now.deed, true)
	case down && at >= 0:
		return nil // it said so before
	case down:
		r.arrive(target, from)
		r.pressed = append(r.pressed, now)
		if r.controls.Hold && now.number >= 0 && !now.momentary {
			return r.wait(now)
		}
		err := r.act(now.deed, true)
		r.pressed[len(r.pressed)-1].chosen = r.chosen
		return err
	case at >= 0:
		now = r.pressed[at]
		r.pressed = slices.Delete(r.pressed, at, at+1)
		if r.waiting != nil && r.waiting.number == now.number {
			r.waiting = nil
			return r.act(now.deed, true)
		}
		return r.letGo(now)
	}
	return nil
}

// arrive remembers what a foot pressed, for whoever looks whether his controller is heard. A program change
// comes from a switch, whatever the mode makes of it.
func (r *Rig) arrive(target *proto.Target, from trigger) {
	if from.sort == proto.Trigger_PROGRAM_CHANGE && (target.Action == proto.Target_LOAD_PRESET || target.Action == proto.Target_CHOOSE_SCENE) {
		target = &proto.Target{Action: proto.Target_SWITCH, Number: from.number % uint32(r.count())}
	}
	r.arrived, r.arrivals = target, r.arrivals+1
}

// leaveScene has a switch know nothing more of the blocks and the scenes.
func (p *press) leaveScene() {
	p.targets = slices.DeleteFunc(slices.Clone(p.targets), func(target *proto.Target) bool {
		return ofBlock(target) || target.Action == proto.Target_CHOOSE_SCENE
	})
}

// letGo ends what a switch did while it was held. If another scene was chosen meanwhile,
// that one says how the blocks and their knobs are.
func (r *Rig) letGo(held press) error {
	if held.chosen != r.chosen {
		held.leaveScene()
	}
	return r.act(held.deed, false)
}

func (r *Rig) eachHeld(change func(*press)) {
	for i := range r.pressed {
		change(&r.pressed[i])
	}
	if r.waiting != nil {
		change(r.waiting)
	}
}

// forget has the switches that are held know nothing more of the preset that was there.
func (r *Rig) forget() {
	r.eachHeld((*press).leaveScene)
}

// aLongPress is how long a foot stays on a switch to do more than press it.
const aLongPress = 500 * time.Millisecond

// wait finds out whether a press becomes a long one, or one of two next to each other.
func (r *Rig) wait(now press) error {
	last := r.count() - 1
	if other := r.waiting; other != nil {
		r.waiting = nil
		switch left, right := min(other.number, now.number), max(other.number, now.number); {
		case left == 0 && right == 1:
			return r.act(only(&proto.Target{Action: proto.Target_PREVIOUS}), true)
		case left == last-1 && right == last:
			return r.act(only(&proto.Target{Action: proto.Target_NEXT}), true)
		}
		if err := r.act(other.deed, true); err != nil {
			return err
		}
	}
	r.presses++
	now.id = r.presses
	r.waiting = &now
	time.AfterFunc(aLongPress, func() { r.queue.put(arrival{long: now.id}) })
	return nil
}

func (r *Rig) pressLong(id int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	press := r.waiting
	if press == nil || press.id != id {
		return nil
	}
	r.waiting, r.sender = nil, press.source
	switch press.number {
	case 0:
		return r.act(only(&proto.Target{Action: proto.Target_TUNER}), true)
	case r.count() - 1:
		return r.act(only(&proto.Target{Action: proto.Target_NEXT_MODE}), true)
	}
	return r.act(press.deed, true)
}

// count is how many switches the controller has.
func (r *Rig) count() int { return int(cmp.Or(r.controls.Switches, usualSwitches)) }

// act moves targets as a foot does. A switch that is not momentary turns them all to the
// other side of where the first one is. When it goes back to a scene, that one says how
// the blocks are.
func (r *Rig) act(deed deed, down bool) error {
	if len(deed.targets) == 0 || !down && !deed.momentary {
		if down {
			r.sync(func(*proto.RigState) {}) // the app shows that it arrived
		}
		return nil
	}
	on := down
	if !deed.momentary {
		on = !r.lit(r.state.Get(), deed.targets[0])
	}
	targets := slices.Clone(deed.targets)
	slices.SortStableFunc(targets, func(one, other *proto.Target) int { return rank(one) - rank(other) })
	back := !on && rank(targets[0]) == 0
	var problem error
	for _, target := range targets {
		if target.Action == proto.Target_CHOOSE_SCENE && !deed.bound {
			on = true
		}
		if back && ofBlock(target) {
			r.restore(target)
			continue
		}
		problem = errors.Join(problem, r.turn(target, on, down))
	}
	r.sync(func(*proto.RigState) {})
	return problem
}

// rank is when a target has its turn: a scene comes before what else a switch does, which
// it would undo, and a preset after it, since that one has other blocks.
func rank(target *proto.Target) int {
	switch target.Action {
	case proto.Target_CHOOSE_SCENE, proto.Target_PREVIOUS_SCENE, proto.Target_NEXT_SCENE:
		return 0
	case proto.Target_LOAD_PRESET, proto.Target_PREVIOUS_PRESET, proto.Target_NEXT_PRESET, proto.Target_PREVIOUS, proto.Target_NEXT:
		return 2
	}
	return 1
}

// restore has a block or a knob as the scene that plays says.
func (r *Rig) restore(target *proto.Target) {
	slot := r.slotOf(target)
	switch {
	case slot == nil:
	case target.Action == proto.Target_BLOCK:
		slot.Switch(r.on(slot.ID))
	default:
		slot.Move(int(target.Knob), r.says(slot.ID, target.Knob), turning)
	}
}

func (r *Rig) turn(target *proto.Target, on, down bool) error {
	value := target.From
	if on {
		value = target.To
	}
	number := int(target.Number)
	switch target.Action {
	case proto.Target_BLOCK:
		if slot := r.slotOf(target); slot != nil {
			slot.Switch(value >= 0.5)
		}
		return nil
	case proto.Target_KNOB:
		if slot := r.slotOf(target); slot != nil {
			slot.Move(int(target.Knob), value, turning)
		}
		return nil
	case proto.Target_VOLUME:
		r.mover.Store(bySwitch)
		r.quieter = r.sender
		r.setVolume(value, turning)
		return nil
	case proto.Target_CHOOSE_SCENE:
		if !on {
			number = r.previous
		}
		return r.choose(number)
	case proto.Target_TUNER:
		r.tuning = asked(number, on)
		r.pedal.Tune(r.tuning)
		return nil
	case proto.Target_BYPASS:
		r.pedal.Bypass(asked(number, on))
		return nil
	}
	if !down {
		return nil // the others know nothing to go back to
	}
	switch target.Action {
	case proto.Target_LOAD_PRESET:
		return r.load(number)
	case proto.Target_SET_MODE:
		return r.setMode(number)
	case proto.Target_NEXT_MODE:
		return r.setMode((int(r.mode) + 1) % len(proto.Mode_name))
	case proto.Target_SHOW_BANK:
		return r.showBank(number)
	case proto.Target_TAP:
		r.tap(r.moment)
	case proto.Target_LOOP_RECORD, proto.Target_LOOP_PLAY, proto.Target_LOOP_CLEAR, proto.Target_LOOP_UNDO:
		return r.loop(target.Action)
	case proto.Target_PREVIOUS, proto.Target_NEXT:
		actions := [...]proto.Target_Action{proto.Target_PREVIOUS_BANK, proto.Target_PREVIOUS_PRESET, proto.Target_PREVIOUS_SCENE}
		if target.Action == proto.Target_NEXT {
			actions = [...]proto.Target_Action{proto.Target_NEXT_BANK, proto.Target_NEXT_PRESET, proto.Target_NEXT_SCENE}
		}
		return r.turn(&proto.Target{Action: actions[r.mode]}, on, down)
	case proto.Target_PREVIOUS_SCENE:
		return r.choose((r.scene + len(r.kept) - 1) % len(r.kept))
	case proto.Target_NEXT_SCENE:
		return r.choose((r.scene + 1) % len(r.kept))
	case proto.Target_PREVIOUS_PRESET:
		return r.loadBeside(-1)
	case proto.Target_NEXT_PRESET:
		return r.loadBeside(1)
	case proto.Target_PREVIOUS_BANK:
		return r.showBankBeside(-1)
	case proto.Target_NEXT_BANK:
		return r.showBankBeside(1)
	case proto.Target_SWITCH:
		deed := r.does(number)
		deed.momentary = false
		return r.act(deed, true)
	}
	return nil
}

// asked is whether something shall be on: 1 always is, 2 never, and else as the switch.
func asked(number int, on bool) bool { return number == 1 || number != 2 && on }

func (r *Rig) setMode(mode int) error {
	if _, ok := proto.Mode_name[int32(mode)]; !ok {
		return errors.New("no such mode")
	}
	r.mode = proto.Mode(mode)
	if place := r.state.Get().Preset; place >= 0 {
		r.bank = int(place) / r.count()
	}
	if r.database != nil {
		r.later.Put("mode", []byte{byte(mode)})
	}
	r.lookAheadSoon()
	return nil
}

// loadBeside loads the preset before or after the one that plays, over empty places and
// round the end.
func (r *Rig) loadBeside(by int) error {
	place := int(r.state.Get().Preset)
	if place < 0 && by < 0 {
		place = 0
	}
	for range places {
		if place = (place + by + places) % places; r.presets[place] != nil {
			return r.load(place)
		}
	}
	return errors.New("no presets")
}

func (r *Rig) showBank(bank int) error {
	if bank < 0 || bank*r.count() >= places {
		return errors.New("no such bank")
	}
	r.bank = bank
	r.lookAheadSoon()
	return nil
}

// showBankBeside goes to the next bank that has a preset.
func (r *Rig) showBankBeside(by int) error {
	count := r.count()
	banks := (places + count - 1) / count
	for bank := r.bank; ; {
		bank = (bank + by + banks) % banks
		here := r.presets[bank*count : min((bank+1)*count, places)]
		if bank == r.bank || slices.ContainsFunc(here, func(preset *proto.Preset) bool { return preset != nil }) {
			return r.showBank(bank)
		}
	}
}

// The choices of the switch of a looper.
const (
	loopStop = iota
	loopRecord
	loopPlay
	loopOverdub
	loopClear
	loopUndo
	loopRedo
)

// plays reports whether the switch of a looper lets a loop be heard.
func plays(loop int) bool { return loop != loopStop && loop != loopRecord && loop != loopClear }

// looper finds the first looper of the chain, and what it does.
func (r *Rig) looper() (slot *effect.Slot, does int) {
	for _, slot := range r.chain.Slots {
		if slot.Kind.Name == "looper" {
			return slot, int(slot.Get(0))
		}
	}
	return nil, loopStop
}

// watchLoops tells the app soon what is on the tapes of the loopers, and again until they
// stay as they are. A tape that is full plays, and an empty one stops, whatever the switch says.
func (r *Rig) watchLoops() {
	if slot, _ := r.looper(); slot == nil || r.looping {
		return
	}
	r.looping = true
	time.AfterFunc(100*time.Millisecond, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.looping = false
		changed, records := false, false
		for i, slot := range r.chain.Slots {
			loop, ok := slot.Loop()
			if !ok {
				continue
			}
			if now := int(slot.Get(0)); loop.Switch == now && !loop.Recording {
				switch {
				case loop.Seconds == 0 && plays(now):
					slot.Set(0, loopStop)
				case now == loopRecord:
					slot.Set(0, loopPlay)
				}
				changed = changed || int(slot.Get(0)) != now
			}
			records = records || loop.Recording || loop.Switch != int(slot.Get(0))
			changed = changed || !protobuf.Equal(loopOf(slot), r.state.Get().Chain[i].Loop)
		}
		if changed {
			r.sync(func(*proto.RigState) {})
		} else if records {
			r.watchLoops()
		}
	})
}

func loopOf(slot *effect.Slot) *proto.Loop {
	loop, ok := slot.Loop()
	if !ok {
		return nil
	}
	return &proto.Loop{Seconds: loop.Seconds, Layered: loop.Layered, Undone: loop.Undone}
}

func (r *Rig) loop(action proto.Target_Action) error {
	slot, now := r.looper()
	if slot == nil {
		return errors.New("there is no looper on the board")
	}
	next := loopPlay
	switch action {
	case proto.Target_LOOP_CLEAR:
		next = loopClear
	case proto.Target_LOOP_RECORD:
		switch now {
		case loopClear:
			next = loopRecord
		case loopStop, loopPlay, loopUndo, loopRedo:
			next = loopOverdub // which records when there is no loop yet
		}
	case proto.Target_LOOP_UNDO:
		loop, _ := slot.Loop()
		if !loop.Layered || !plays(now) {
			return nil
		}
		if next = loopUndo; loop.Undone {
			next = loopRedo
		}
	default:
		if plays(now) {
			next = loopStop
		}
	}
	slot.Set(0, float32(next))
	return nil
}

// lit reports whether a target is on, which is the light of its switch. It is seen from
// how things are, so that it is right whoever changed them.
func (r *Rig) lit(state *proto.RigState, target *proto.Target) bool {
	number := int32(target.Number)
	_, loop := r.looper()
	switch target.Action {
	case proto.Target_BLOCK, proto.Target_KNOB:
		slot := r.slotOf(target)
		if slot == nil {
			return false
		}
		if target.Action == proto.Target_BLOCK {
			return slot.On() == (target.To >= 0.5)
		}
		return nearer(slot.Get(int(target.Knob)), target)
	case proto.Target_VOLUME:
		return nearer(float32frombits(&r.volume), target)
	case proto.Target_CHOOSE_SCENE:
		return r.scene == int(number)
	case proto.Target_LOAD_PRESET:
		return state.Preset == number
	case proto.Target_SET_MODE:
		return r.mode == proto.Mode(number)
	case proto.Target_SHOW_BANK:
		return r.bank == int(number)
	case proto.Target_TUNER:
		return r.tuning
	case proto.Target_BYPASS:
		return r.pedal.Bypassed()
	case proto.Target_LOOP_RECORD:
		return loop == loopRecord || loop == loopOverdub
	case proto.Target_LOOP_PLAY:
		return plays(loop)
	}
	return false
}

func nearer(value float32, target *proto.Target) bool {
	return max(value-target.To, target.To-value) < max(value-target.From, target.From-value)
}
