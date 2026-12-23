package rig

import (
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
)

// usual is what controllers send as they are delivered, and what other pedals listen to, for
// those that nobody taught to the pedal. A learned one always comes first.
//
// These do something with any value but 0, which many controllers send when the foot goes.
var usual = map[uint32]proto.Target_Action{
	86:  proto.Target_TUNER,
	103: proto.Target_NEXT_BANK,
	104: proto.Target_PREVIOUS_BANK,
	105: proto.Target_NEXT_PRESET,
	106: proto.Target_PREVIOUS_PRESET,
	108: proto.Target_NEXT_SCENE,
	109: proto.Target_PREVIOUS_SCENE,
	111: proto.Target_LOOP_PLAY,
	112: proto.Target_LOOP_RECORD,
	113: proto.Target_LOOP_CLEAR,
}

// usualTreadle is the expression pedal that a control change belongs to, or -1. Most
// numbers belong to one only once they have moved as only a pedal does.
func usualTreadle(number uint32, moves bool) int {
	switch {
	case number == 4 || number == 11 || number == 27 || number == 89:
		return 0
	case number == 7:
		return 1
	case number >= 20 && number <= 25 && moves:
		return int(number) - 18
	case number == 64 || number >= 17 && number <= 25 || number >= 65 && number <= 68 || number >= 80 && number <= 86 ||
		number >= 102 && number <= 118 || !moves:
		return -1
	}
	return 0
}

func (r *Rig) followUsual(arrival arrival, trigger trigger, before sound, last *sound) error {
	number, value := trigger.number, trigger.value
	do := func(action proto.Target_Action, number uint32) error {
		return r.step(arrival, &proto.Target{Action: action, Number: number}, true, false)
	}
	hold := func(number uint32) error {
		return r.step(arrival, &proto.Target{Action: proto.Target_SWITCH, Number: number}, value >= 64, true)
	}
	switch trigger.sort {
	case proto.Trigger_PROGRAM_CHANGE:
		r.mu.Lock()
		mode, count, scenes := r.mode, uint32(r.count()), uint32(len(r.kept))
		r.mu.Unlock()
		switch {
		case mode == proto.Mode_PRESET:
			return do(proto.Target_LOAD_PRESET, number)
		case mode == proto.Mode_SCENE && number < scenes: // also those beyond the switches
			return do(proto.Target_CHOOSE_SCENE, number)
		}
		return do(proto.Target_SWITCH, number%count)
	case proto.Trigger_NOTE:
		if value > 0 {
			return do(proto.Target_BYPASS, 0)
		}
		return nil
	}
	if number < 64 && number >= 32 {
		coarse := trigger
		coarse.number -= 32
		if main := r.lastOf(coarse); main.source == arrival.source && arrival.at.Sub(main.at) < together {
			return nil // the position of the same pedal, more finely
		}
	}
	if number == 0 || number == 32 || number == 6 || number == 38 || number >= 98 && number <= 101 || number >= 120 {
		return nil // banks, settings and modes of an instrument, which no foot sends
	}
	if last.moves && !before.moves {
		// it was no switch, whatever its first message did
		if err := r.step(arrival, &proto.Target{}, false, true); err != nil {
			return err
		}
		if last.bypass > 0 {
			if err := do(proto.Target_BYPASS, last.bypass); err != nil {
				return err
			}
			last.bypass = 0
		}
	}
	if treadle := usualTreadle(number, last.moves); treadle >= 0 {
		r.moveTo(treadle, arrival.source, float32(value)/127)
		return nil
	}
	switch action := usual[number]; {
	case number == 110:
		one := &proto.Target{Action: proto.Target_LOOP}
		if value > 0 { // the foot was gone, though many controllers do not tell
			if err := r.step(arrival, one, false, true); err != nil {
				return err
			}
		}
		return r.step(arrival, one, value > 0, true)
	case number == 114 || number == 115:
		if value > 0 {
			return do(proto.Target_LOOP_UNDO, number-113)
		}
	case action != proto.Target_NOTHING:
		if value > 0 {
			return do(action, 0)
		}
	case number == 64:
		if value >= 64 {
			return do(proto.Target_TAP, 0)
		}
	case number == 85 && value >= 1 && value <= 3:
		return do(proto.Target_SET_MODE, value-1)
	case number == 85:
		if value >= 64 {
			return do(proto.Target_NEXT_MODE, 0)
		}
	case number == 102 && value > 0:
		return do(proto.Target_SHOW_BANK, value-1)
	case number == 107 && value > 0:
		return do(proto.Target_CHOOSE_SCENE, value%127-min(value%127, 1)) // 127 is the first
	case number >= 102 && number <= 118: // more loops, of which ours has one
	case number >= 17 && number <= 19:
		return r.turnTo(arrival, number-17, value >= 64)
	case number == 2 && value == 5, number == 24 && (value == 127 || value == 0 && before.value != 127):
		return do(proto.Target_PREVIOUS, 0)
	case number == 3 && value == 5, number == 25 && (value == 127 || value == 0 && before.value != 127):
		return do(proto.Target_NEXT, 0)
	case number >= 20 && number <= 23:
		if value == 0 || value == 127 {
			return hold(number - 20)
		}
	case number >= 65 && number <= 68:
		return hold(number - 64)
	case number >= 80 && number <= 83:
		return hold(number - 80)
	case value == 127 || value >= 64 && value == before.strong:
		if last.bypass == 0 {
			if last.bypass = 2; r.pedal.Bypassed() {
				last.bypass = 1
			}
		}
		return do(proto.Target_BYPASS, 0)
	}
	return nil
}

// turnTo has a switch on or off in the mode for the blocks, as the value says. In the
// others it is a press.
func (r *Rig) turnTo(arrival arrival, number uint32, on bool) error {
	r.mu.Lock()
	targets := r.does(int(number)).targets
	press := on
	if r.mode == proto.Mode_STOMP {
		press = len(targets) > 0 && r.lit(r.state.Get(), targets[0]) != on
	}
	r.mu.Unlock()
	if !press {
		return nil
	}
	return r.step(arrival, &proto.Target{Action: proto.Target_SWITCH, Number: number}, true, false)
}
