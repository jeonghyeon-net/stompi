package rig

import (
	"context"
	"errors"
	"log"
	"math"
	"slices"
	"sync/atomic"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/service"
	protobuf "google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

// Radio finds Bluetooth controllers, and keeps those that the player wants.
type Radio interface {
	Find(context context.Context, found func([]*proto.Found) error) error
	Keep(controller *proto.Controller) error
	Forget(id string) error
}

func float32frombits(bits *atomic.Uint32) float32 { return math.Float32frombits(bits.Load()) }

// settings are the ones for all controllers, with the controllers that are there.
func (r *Rig) settings() *proto.Controls {
	return &proto.Controls{Switches: r.controls.Switches, Channel: r.controls.Channel, Hold: r.controls.Hold,
		Controls: r.controls.Controls, Bindings: r.controls.Bindings, Controllers: r.controllers}
}

func (r *Rig) readControls() {
	if data, err := r.database.Get("mode"); err == nil && len(data) == 1 && int(data[0]) < len(proto.Mode_name) {
		r.mode = proto.Mode(data[0])
	}
	controls := &proto.Controls{}
	if data, err := r.database.Get("controls"); err == nil {
		if err := protobuf.Unmarshal(data, controls); err != nil {
			log.Print("controls: ", err)
			return
		}
		r.setControls(controls)
	}
}

func (r *Rig) setControls(controls *proto.Controls) {
	r.controls, r.lessons = controls, &lessons{}
	for _, control := range controls.Controls {
		for i, trigger := range control.Triggers {
			all := &r.lessons[trigger.Sort][trigger.Number]
			*all = append(*all, learned{control, trigger.Channel, i > 0})
		}
	}
}

func (r *Rig) keepControls() {
	data, err := protobuf.Marshal(r.controls)
	if err != nil {
		log.Print("controls: ", err)
	} else if r.database != nil {
		r.later.Put("controls", data)
	}
}

func (r *Rig) Configure(_ context.Context, request *proto.Controls) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	next := protobuf.CloneOf(request)
	next.Controllers, next.Bindings, next.Controls = nil, r.controls.Bindings, nil
	if next.Switches > mostSwitches || next.Channel > 16 || len(request.Controls) > 64 {
		return service.Answer(errors.New("a controller has at most 10 switches, on channel 1 to 16"))
	}
	for _, control := range request.Controls {
		if err := r.checkControl(control); err != nil {
			return service.Answer(err)
		}
		// what is learned again takes the place of what it was
		next.Controls = slices.DeleteFunc(next.Controls, func(old *proto.Control) bool {
			return alike(old, control)
		})
		next.Controls = append(next.Controls, protobuf.CloneOf(control))
	}
	r.setControls(next)
	if place := r.state.Get().Preset; place >= 0 {
		r.bank = int(place) / r.count()
	} else {
		r.bank = 0
	}
	r.keepControls()
	r.sync(func(*proto.RigState) {})
	r.hold()
	r.lookAheadSoon()
	return service.Answer(nil)
}

// alike reports whether two controls are the same switch or pedal. Several switches may
// send the same control change, each with a value of its own. That of a note is only how
// hard it was hit.
func alike(first, second *proto.Control) bool {
	one, other := first.Triggers[0], second.Triggers[0]
	return one.Sort == other.Sort && one.Channel == other.Channel && one.Number == other.Number &&
		(one.Value == other.Value || one.Sort == proto.Trigger_NOTE || first.Press != proto.Control_REPEATS || second.Press != proto.Control_REPEATS)
}

func (r *Rig) checkControl(control *proto.Control) error {
	if len(control.Triggers) == 0 || len(control.Triggers) > 16 || control.Target == nil {
		return errors.New("a control needs a message and something to do")
	}
	for _, trigger := range control.Triggers {
		if trigger.Sort < 0 || trigger.Sort > proto.Trigger_NOTE || trigger.Number > 127 || trigger.Value > 127 || trigger.Channel > 16 {
			return errors.New("no such message")
		}
	}
	number := control.Target.Number
	if control.Press == proto.Control_MOVES {
		if control.Target.Action != proto.Target_EXPRESSION || number >= pedals {
			return errors.New("something that moves can only be an expression pedal")
		}
		return nil
	}
	switch action := control.Target.Action; {
	case action == proto.Target_EXPRESSION || ofBlock(control.Target):
		return errors.New("bind the switch in the preset to do that")
	case action == proto.Target_SWITCH && number >= mostSwitches:
		return errors.New("a controller has at most 10 switches")
	}
	return r.checkTarget(control.Target)
}

// Present tells of a controller that is known: whether it is connected.
func (r *Rig) Present(controller *proto.Controller) {
	r.mu.Lock()
	defer r.mu.Unlock()
	at := slices.IndexFunc(r.controllers, func(known *proto.Controller) bool { return known.Id == controller.Id })
	r.controllers = slices.Clone(r.controllers)
	if at < 0 {
		r.controllers = append(r.controllers, controller)
	} else {
		r.controllers[at] = controller
	}
	r.tell(func(*proto.RigState) {})
	if !controller.Connected {
		r.queue.put(arrival{source: controller.Id, left: true})
	}
}

// Absent tells of a controller that is unplugged, or that the player does not want any more.
func (r *Rig) Absent(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.controllers = slices.DeleteFunc(slices.Clone(r.controllers), func(known *proto.Controller) bool { return known.Id == id })
	r.tell(func(*proto.RigState) {})
	r.queue.put(arrival{source: id, left: true})
}

// Refresh looks again at what the lights of the switches show, such as the bypass.
func (r *Rig) Refresh() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tell(func(*proto.RigState) {})
}

var errRadio = errors.New("the pedal has no Bluetooth now")

func (r *Rig) Find(context context.Context, _ *emptypb.Empty, stream proto.ControllersFindServerStream) error {
	if r.Radio == nil {
		return errRadio
	}
	return r.Radio.Find(context, func(found []*proto.Found) error { return stream.Send(&proto.Nearby{Found: found}) })
}

func (r *Rig) Keep(_ context.Context, controller *proto.Controller) (*emptypb.Empty, error) {
	if r.Radio == nil {
		return service.Answer(errRadio)
	}
	return service.Answer(r.Radio.Keep(controller))
}

func (r *Rig) Forget(_ context.Context, controller *proto.Controller) (*emptypb.Empty, error) {
	if r.Radio == nil {
		return service.Answer(errRadio)
	}
	return service.Answer(r.Radio.Forget(controller.Id))
}
